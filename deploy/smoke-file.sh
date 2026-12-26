#!/usr/bin/env bash
# End-to-end check of the file service. usage: deploy/smoke-file.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-file.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

# The paths carved out of catalog's prefixes must reach file.
id=00000000-0000-0000-0000-000000000000
expect 401 -X POST "$base/v1/versions/$id/uploads"
expect 401 -X POST "$base/v1/projects/$id/uploads"
expect 401 "$base/v1/versions/$id/test-download"
# A made-up session is checked with identity, so this fails without it.
expect 401 -X POST -H 'Cookie: __Host-session=smoke' "$base/v1/uploads/$id/complete"
echo "smoke ok: file"
