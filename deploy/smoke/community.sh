#!/usr/bin/env bash
# End-to-end check of the community service. usage: deploy/smoke/community.sh <base-url>
set -euo pipefail
base=${1:?usage: community.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 401 "$base/v1/me/follows"
expect 401 "$base/v1/me/logs"
expect 401 "$base/v1/me/shared-instances"
expect 401 "$base/v1/me/friends"
expect 401 "$base/v1/me/blocks"
expect 401 "$base/v1/friend-invites/NONE"
expect 404 "$base/v1/shared-instances/00000000"
expect 404 "$base/v1/logs/00000000-0000-0000-0000-000000000000"
# Answered by community from catalog, so both are up.
expect 404 "$base/v1/projects/00000000-0000-0000-0000-000000000000/comments"
echo "smoke ok: community"
