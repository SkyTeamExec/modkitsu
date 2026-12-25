#!/usr/bin/env bash
# End-to-end check of the search service. usage: deploy/smoke-search.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-search.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

# Both reach Meilisearch.
expect 200 "$base/v1/search?q=smoke&limit=1"
expect 404 "$base/v1/projects/00000000-0000-0000-0000-000000000000/similar"
echo "smoke ok: search"
