#!/usr/bin/env bash
# End-to-end check of the catalog service. usage: deploy/smoke-catalog.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-catalog.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

# Both read the database.
expect 200 "$base/v1/projects?limit=1"
expect 404 "$base/v1/projects/smoke-no-such-project"
expect 401 -X POST "$base/v1/projects"
echo "smoke ok: catalog"
