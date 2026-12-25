#!/usr/bin/env bash
# End-to-end check of the analytics service. usage: deploy/smoke-analytics.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-analytics.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 401 "$base/v1/projects/00000000-0000-0000-0000-000000000000/stats"
# Recording views is not reachable from outside.
expect 404 -X POST "$base/v1/views"
echo "smoke ok: analytics"
