#!/usr/bin/env bash
# End-to-end check of the ping service. usage: deploy/smoke/ping.sh <base-url>
set -euo pipefail
base=${1:?usage: ping.sh <base-url>}
base=${base%/}
out=$(mktemp)
trap 'rm -f "$out"' EXIT

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o "$out" -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $* $(cat "$out")" >&2; exit 1; }
}

expect 201 -H 'Content-Type: application/json' -d '{"message":"smoke"}' "$base/v1/pings"
id=$(sed -n 's/.*"id":"\([^"]*\)".*/\1/p' "$out")
[ -n "$id" ] || { echo "no id in response: $(cat "$out")" >&2; exit 1; }

deadline=$((SECONDS + 10))
while :; do
  expect 200 "$base/v1/pings/$id"
  grep -q '"processed_at":"' "$out" && break
  [ "$SECONDS" -lt "$deadline" ] || { echo "ping $id not processed within 10s" >&2; exit 1; }
  sleep 0.5
done

expect 404 "$base/v1/pings/00000000-0000-0000-0000-000000000000"
echo "smoke ok: $id"
