#!/usr/bin/env bash
# Stage 5 "done when": search keeps working while Qdrant is down. Runs against
# the compose stack with the real engines and model, stops and restarts Qdrant,
# and can be run again.
# usage: docker compose -f deploy/compose.yaml up -d --wait --build && deploy/e2e/search.sh
# Needs curl, jq, python3 and sha512sum.
set -euo pipefail
# shellcheck source=deploy/e2e/lib.sh
. "$(dirname "$0")/lib.sh"
search=${SEARCH_URL:-http://localhost:8085}

# publish <slug> <title> <summary>: a public project with one reviewed version; sets $project.
publish() {
  project=$(api creator POST "$catalog/v1/projects" \
    "{\"slug\":\"$1-$run\",\"type\":\"mod\",\"title\":\"$2\",\"summary\":\"$3\",\"license\":\"MIT\"}" | jq -er .id)
  python3 - "$work/mod.jar" "$1-$run" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w") as z:
    z.writestr("fabric.mod.json", '{"schemaVersion":1,"id":"e2e","version":"1.0.0"}')
    z.writestr("nonce.txt", sys.argv[2])
PY
  publish_version 1.0.0 "$work/mod.jar"
  api creator PATCH "$catalog/v1/projects/$project" '{"visibility":"public"}' >/dev/null
}

# query <q>: sets $body and $seconds; fails unless the answer is 200.
query() {
  local out
  out=$(curl -sS -m 10 -G --data-urlencode "q=$1" -d loader=fabric -w '\n%{http_code} %{time_total}' "$search/v1/search")
  read -r code seconds <<<"${out##*$'\n'}"
  body=${out%$'\n'*}
  [ "$code" = 200 ] || fail "search \"$1\" = $code $body"
}
titles() { jq -c '[.items[].title]' <<<"$body"; }
# first <q> <title>: the best hit is that title.
first() { query "$1" && [ "$(jq -r '.items[0].title' <<<"$body")" = "$2" ]; }
found() { query "$1" && jq -e --arg id "$2" 'any(.items[]; .id == $id)' <<<"$body" >/dev/null; }
similar() { curl -sS -m 10 "$search/v1/projects/$1/similar"; }
has_similar() { similar "$1" | jq -e '.items | length >= 2' >/dev/null; }

step "publish three mods through scan and moderation"
signin
publish dread "Deep Dread" "Underground caverns turn pitch black and terrifying, with eerie noises and lurking monsters"
dread=$project
publish harvest "Harvest Helper" "Replants wheat and carrots for you after picking them"
harvest=$project
publish sort "Chest Sorter" "Tidies your storage boxes with one click"
chests=$project

step "found by a typo"
wait_for "indexing" found "Harvest Helper" "$chests" # the last one announced
wait_for "the new projects" found "Harvest Helper" "$harvest"
first "Harvset Helpr" "Harvest Helper" || fail "typo search = $(titles)"
echo "   \"Harvset Helpr\" -> $(titles) in ${seconds}s"

step "found by meaning (no word of the query is in the text)"
# The first run waits for the model to download.
wait_for "meaning search" first "make caves scarier" "Deep Dread"
query "make caves scarier"
echo "   \"make caves scarier\" -> $(titles) in ${seconds}s"

step "similar projects"
wait_for "similar projects" has_similar "$dread"
echo "   like Deep Dread: $(similar "$dread" | jq -c '[.items[].title]')"
similar "$dread" | jq -e --arg id "$dread" 'all(.items[]; .id != $id)' >/dev/null || fail "a project is similar to itself"

step "docker stop qdrant: keyword search still answers, quickly"
qdrant=$("${compose[@]}" ps -q qdrant)
[ -n "$qdrant" ] || fail "no qdrant container"
trap 'docker start "$qdrant" >/dev/null 2>&1; rm -rf "$work"' EXIT
docker stop "$qdrant" >/dev/null
slowest=0
for _ in $(seq 10); do
  first "Harvset Helpr" "Harvest Helper" || fail "typo search without Qdrant = $(titles)"
  slowest=$(python3 -c 'import sys;print(max(map(float,sys.argv[1:])))' "$slowest" "$seconds")
done
python3 -c 'import sys;sys.exit(float(sys.argv[1])>1)' "$slowest" || fail "too slow without Qdrant: ${slowest}s"
echo "   \"Harvset Helpr\" -> $(titles), slowest of 10: ${slowest}s"
query "make caves scarier"
echo "   \"make caves scarier\" -> $(titles) in ${seconds}s (keywords only)"
code=$(status "$search/v1/projects/$dread/similar")
[ "$code" = 503 ] || fail "similar without Qdrant = $code"

step "docker start qdrant: meaning search returns, and a reindex keeps it"
docker start "$qdrant" >/dev/null
wait_for "meaning search again" first "make caves scarier" "Deep Dread"
"${compose[@]}" exec -T search /app reindex
first "make caves scarier" "Deep Dread" || fail "after reindex = $(titles)"
first "Harvset Helpr" "Harvest Helper" || fail "after reindex = $(titles)"
echo "   reindexed; both queries still answer"

echo "PASS: stage 5"
