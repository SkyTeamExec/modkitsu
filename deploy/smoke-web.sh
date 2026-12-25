#!/usr/bin/env bash
# End-to-end check of the web app. usage: deploy/smoke-web.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-web.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 10 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 200 "$base/"
expect 200 "$base/legal/terms"
# Answered by catalog: the web app reaches the services.
expect 404 "$base/projects/smoke-no-such-project"
curl -sS -m 10 -o /dev/null -D - "$base/" | grep -qi '^content-security-policy:.*nonce-' ||
  { echo "no content security policy" >&2; exit 1; }
echo "smoke ok: web"
