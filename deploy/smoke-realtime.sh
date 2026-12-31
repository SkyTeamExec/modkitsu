#!/usr/bin/env bash
# End-to-end check of the realtime service. usage: deploy/smoke-realtime.sh <base-url>
set -euo pipefail
base=${1:?usage: smoke-realtime.sh <base-url>}
base=${base%/}

# It opens a WebSocket for whoever comes, and then waits: curl ends that by its time limit.
got=$(curl -sS -m 3 --http1.1 -o /dev/null -w '%{http_code}' -H 'Connection: Upgrade' -H 'Upgrade: websocket' \
  -H 'Sec-WebSocket-Version: 13' -H 'Sec-WebSocket-Key: c21va2Utb2Ytcm9vbSE=' "$base/v1/live" 2>/dev/null) || true
[ "$got" = 101 ] || { echo "want 101, got $got: $base/v1/live" >&2; exit 1; }
echo "smoke ok: realtime"
