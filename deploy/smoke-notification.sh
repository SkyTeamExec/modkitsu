#!/usr/bin/env bash
# End-to-end check of the notification service. usage: deploy/smoke-notification.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-notification.sh <base-url>}
base=${base%/}

# expect <status> <curl args...>
expect() {
  local want=$1 got
  shift
  got=$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$@") || { echo "request failed: $*" >&2; exit 1; }
  [ "$got" = "$want" ] || { echo "want $want, got $got: $*" >&2; exit 1; }
}

expect 401 "$base/v1/me/notifications"
# Signed out and about nothing.
expect 422 "$base/v1/live"
# A made-up session is checked with identity, so this fails without it.
expect 401 -H 'Cookie: __Host-session=smoke' "$base/v1/me/notification-preferences"
echo "smoke ok: notification"
