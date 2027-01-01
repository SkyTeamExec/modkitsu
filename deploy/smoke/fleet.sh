#!/usr/bin/env bash
# End-to-end check of the fleet service. usage: deploy/smoke/fleet.sh <base-url>
set -euo pipefail
base=${1:?usage: fleet.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 200 "$base/v1/play"
expect 200 "$base/v1/status"
expect 401 -X POST "$base/v1/worlds"
expect 401 "$base/v1/me/webhook"
expect 401 "$base/v1/servers"
expect 401 "$base/v1/admin/fleet/relays"
echo "smoke ok: fleet"
