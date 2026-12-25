#!/usr/bin/env bash
# End-to-end check of the revenue service. usage: deploy/smoke-revenue.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-revenue.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 401 "$base/v1/me/revenue"
expect 401 "$base/v1/admin/revenue/settlements"
echo "smoke ok: revenue"
