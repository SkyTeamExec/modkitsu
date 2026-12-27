#!/usr/bin/env bash
# Stage 8: real downloads and views, one event delivered twice and counted once,
# a month of days closed, a settlement with uneven shares, a ledger that sums to
# zero and a reversal, against the compose stack. Can be run again. Takes about
# three minutes, two of them waiting out NATS's duplicate window.
# usage: docker compose -f deploy/compose.yaml up -d --wait --build && deploy/e2e/revenue.sh
# Needs curl, jq, python3 and sha512sum.
set -euo pipefail
# shellcheck source=deploy/e2e/lib.sh
. "$(dirname "$0")/lib.sh"
site=${SITE_URL:-http://localhost:8080}
analytics=${ANALYTICS_URL:-http://localhost:8089}
token=dev-only-views-ingest-token # the public development value of compose.yaml
browser='Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0'

sql() { "${compose[@]}" exec -T postgres psql -qtAX -v ON_ERROR_STOP=1 -U modkitsu -d "$1" -c "$2"; }
equals() { [ "$1" = "$2" ] || fail "$3: got '$1', want '$2'"; }

signin
login member "member$run"
member_id=$(api member GET "$identity/v1/me" | jq -er .id)
creator_id=$(api creator GET "$identity/v1/me" | jq -er .id)

# create <slug>: a public project with one published version; sets $project and $version.
create() {
  project=$(api creator POST "$catalog/v1/projects" "$(jq -n --arg slug "$1-$run" --arg title "$1 $run" \
    '{$slug, type: "mod", $title, summary: "Revenue end to end", body_md: "", license: "MIT"}')" | jq -er .id)
  python3 - "$work/mod.jar" "$1-$run" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w") as z:
    z.writestr("fabric.mod.json", '{"schemaVersion":1,"id":"e2e","version":"1.0.0"}')
    z.writestr("nonce.txt", sys.argv[2])
PY
  publish_version 1.0.0 "$work/mod.jar"
  api creator PATCH "$catalog/v1/projects/$project" '{"visibility":"public"}' >/dev/null
}
# team <creator share> <member share>
team() {
  api creator PUT "$catalog/v1/projects/$project/members" "{\"members\":[
    {\"user_id\":\"$creator_id\",\"role\":\"owner\",\"share_bps\":$1},
    {\"user_id\":\"$member_id\",\"role\":\"maintainer\",\"share_bps\":$2}]}" >/dev/null
}

step "two projects, one of them shared 70/30"
create shared
shared=$project shared_version=$version
team 10000 0
api member POST "$catalog/v1/projects/$shared/members/accept" >/dev/null
team 7000 3000
create solo
solo=$project
ours="'$shared','$solo'"

step "downloads and views while ClickHouse is down, so that they wait in the buffer"
"${compose[@]}" stop clickhouse >/dev/null
# download <address> [user agent]
download() {
  equals "$(status -A "${2:-$browser}" -H "X-Forwarded-For: $1" "$catalog/v1/versions/$shared_version/download")" 302 download
}
# view <project> <address> [user agent]
view() {
  equals "$(status -X POST -A "${3:-$browser}" -H "X-Forwarded-For: $2" -H "Authorization: Bearer $token" \
    -d "{\"project_id\":\"$1\"}" "$analytics/v1/views")" 204 view
}
download 192.0.2.1
download 192.0.2.1 # the same visitor again: one download
download 192.0.2.2
download 192.0.2.3 'Googlebot/2.1' # a bot: none
view "$shared" 192.0.2.1
view "$shared" 192.0.2.2
view "$solo" 192.0.2.1
view "$solo" 192.0.2.9 'Googlebot/2.1'
# Through the gateway and the web server, as a browser does; twice from one visitor.
for _ in 1 2; do equals "$(status -A "$browser" "$site/projects/shared-$run")" 200 "project page"; done
# The team looking at its own page is not a view.
equals "$(status -A "$browser" -b "$work/creator" "$site/projects/shared-$run")" 200 "own page"
pending() { sql analytics "SELECT count(*) FROM pending_events WHERE project_id IN ($ours) AND kind = '$1'"; }
buffered() { [ "$(pending download)" = 3 ] && [ "$(pending view)" = 5 ]; }
wait_for "3 downloads and 5 views in the buffer (have $(pending download) and $(pending view))" buffered
equals "$(sql analytics "SELECT count(*) FROM pending_events WHERE visitor_hash LIKE '%192.0.2.%'")" 0 "raw addresses"

step "the same download events delivered a second time"
# NATS itself drops a repeat within two minutes; past that the consumer must.
sleep 125
where="subject = 'analytics.download.recorded.v1' AND payload->'data'->>'project_id' = '$shared'"
sql catalog "UPDATE outbox SET published_at = NULL, next_attempt_at = now() WHERE $where"
resent() { [ "$(sql catalog "SELECT count(*) FROM outbox WHERE $where AND published_at IS NULL")" = 0 ]; }
wait_for "the events to be sent again" resent
sleep 3
equals "$(pending download)" 3 "downloads after redelivery"

step "close every day of a past month"
# The month before anything that is closed already, so that it holds only these events.
month=$(sql analytics "SELECT to_char(date_trunc('month', coalesce(min(day), (now() AT TIME ZONE 'utc')::date)) - interval '1 month', 'YYYY-MM') FROM closed_days")
last=$(python3 -c 'import calendar,sys; y, m = map(int, sys.argv[1].split("-")); print("%s-%02d" % (sys.argv[1], calendar.monthrange(y, m)[1]))' "$month")
sql analytics "UPDATE pending_events SET occurred_at = '$month-15 12:00+00' WHERE project_id IN ($ours)"
"${compose[@]}" up -d --wait clickhouse >/dev/null
closed() { "${compose[@]}" exec -T analytics /app close "$month-01" "$last"; }
wait_for "the days of $month to close" closed
stats() { api creator GET "$site/v1/projects/$1/stats?days=365" | jq -r '"\(.totals.downloads) \(.totals.views)"'; }
equals "$(stats "$shared")" "2 3" "downloads and views of the shared project"
equals "$(stats "$solo")" "0 1" "downloads and views of the other"
counted() { [ "$(api creator GET "$catalog/v1/projects/shared-$run" | jq .downloads)" = 2 ]; }
wait_for "the download count on the project" counted

step "settle $month five times at once"
net=1000001
received() { [ "$(sql revenue "SELECT count(*) FROM (SELECT 1 FROM day_parts WHERE to_char(day, 'YYYY-MM') = '$month' GROUP BY day HAVING count(*) = max(parts)) d")" = "${last##*-}" ]; }
wait_for "revenue to hear of every day" received
settle() {
  status -X POST -b "$work/admin" -H "X-CSRF-Token: $(cat "$work/admin.csrf")" \
    -d "{\"period\":\"$month\",\"net_micros\":$net}" "$site/v1/admin/revenue/settlements"
}
for i in 1 2 3 4 5; do settle >"$work/settle$i" & done
wait
equals "$(for i in 1 2 3 4 5; do cat "$work/settle$i"; echo; done | sort | uniq -c | tr -s ' \n' ' ')" " 4 200 1 201 " "settlement statuses"
tx=$(api admin GET "$site/v1/admin/revenue/settlements" | jq -er --arg m "$month" '.items[] | select(.period == $m and .reversal_id == null) | .transaction_id')
entry() { sql revenue "SELECT coalesce(sum(amount_micros), 0) FROM ledger_entries WHERE transaction_id = '$tx' AND account = '$1'"; }
balance() { api "$1" GET "$site/v1/me/revenue" | jq .balance_micros; }
# 80% to creators, 3 views to 1 between the projects, 70/30 inside the shared one.
echo "net $net: creator $(balance creator), member $(balance member), platform $(entry platform)"
equals "$(($(balance creator) + $(balance member) + $(entry platform)))" "$net" "parts of the net"
equals "$(entry ad_network)" "-$net" "ad network"
equals "$(balance member)" 180000 "the 30% of 3/4 of 80%"
equals "$(balance creator)" 620000 "the rest of the creators' part"
equals "$(sql revenue "SELECT count(*) FROM (SELECT 1 FROM ledger_entries GROUP BY transaction_id, currency HAVING sum(amount_micros) <> 0) u")" 0 "unbalanced transactions"
equals "$(sql revenue "SELECT sum(amount_micros) FROM ledger_entries")" 0 "ledger sum"
# shellcheck disable=SC2016 # a literal dollar sign
grep -q '\$0\.62' <<<"$(curl -sS -b "$work/creator" "$site/revenue")" || fail "the revenue page does not show the balance"
# ask: what the site answers to a withdrawal of the creator
ask() {
  curl -sS -X POST -b "$work/creator" -H "X-CSRF-Token: $(cat "$work/creator.csrf")" \
    -d "{\"id\":\"$(python3 -c 'import uuid; print(uuid.uuid4())')\",\"method\":\"charity\",\"amount_micros\":100000,\"destination\":\"Example Fund\"}" \
    "$site/v1/me/payouts" | jq -r .code
}
# method <id> <true|false>
method() {
  api admin PUT "$site/v1/admin/revenue/methods/$1" \
    "{\"enabled\":$2,\"fee_bps\":0,\"min_fee_micros\":0,\"minimum_micros\":1000}" >/dev/null
}
for id in paypal usdc gift_card charity; do method "$id" false; done
equals "$(ask)" payouts_disabled "a withdrawal while no method is on"
method charity true
equals "$(ask)" two_factor_needed "a withdrawal without two-factor"
method charity false
told() { api member GET "$site/v1/me/notifications" | jq -e --arg m "$month" 'any(.items[]; .kind == "revenue" and (.message | contains($m)))' >/dev/null; }
wait_for "the member to be told" told

step "reverse it"
reverse() {
  status -X POST -b "$work/admin" -H "X-CSRF-Token: $(cat "$work/admin.csrf")" "$site/v1/admin/revenue/transactions/$tx/reversal"
}
equals "$(reverse)" 201 reversal
equals "$(reverse)" 200 "reversal again"
equals "$(balance creator) $(balance member)" "0 0" "balances after the reversal"
equals "$(sql revenue "SELECT sum(amount_micros) FROM ledger_entries")" 0 "ledger sum after the reversal"
if sql revenue "DELETE FROM ledger_entries" 2>/dev/null; then fail "ledger entries could be deleted"; fi

echo "PASS: revenue"
