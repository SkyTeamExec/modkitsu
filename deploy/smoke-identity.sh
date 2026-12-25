#!/usr/bin/env bash
# End-to-end check of the identity service. usage: deploy/smoke-identity.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-identity.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 401 "$base/v1/me"
# A made-up session is looked up in PostgreSQL, so this fails without the database.
expect 401 -H 'Cookie: __Host-session=smoke' "$base/v1/me"
expect 404 "$base/v1/auth/none/start"
echo "smoke ok: identity"
