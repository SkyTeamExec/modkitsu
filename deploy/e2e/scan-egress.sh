#!/usr/bin/env bash
# The scanner's only way out is a proxy that reaches the bucket's host and
# nothing else. Needs helm, docker, curl and the internet.
# usage: deploy/e2e/scan-egress.sh
set -euo pipefail
dir=$(cd "$(dirname "$0")/.." && pwd)
fail() { echo "FAIL: $*" >&2; exit 1; }

chart=$(helm template scan "$dir/chart" -f "$dir/values/scan.yaml" --set-string image.tag=x)
! grep -q ipBlock <<<"$chart" || fail "the scanner may reach address ranges"
grep -q 'app.kubernetes.io/name: scan-egress' <<<"$chart" || fail "the scanner may not reach the proxy"
grep -q 'http://scan-egress:3128' <<<"$chart" || fail "the scanner does not use the proxy"

# The image and user of the manifest, with a public host standing in for the bucket.
image=$(sed -n 's/^ *image: //p' "$dir/cluster/scan-egress.yaml")
proxy=$(docker run -d --rm --user 13:13 --read-only --tmpfs /tmp -p 127.0.0.1::3128 \
  -e S3_ENDPOINT=https://www.cloudflare.com -v "$dir/cluster/scan-egress.sh:/etc/egress/start.sh:ro" \
  --entrypoint sh "$image" /etc/egress/start.sh)
trap 'docker stop "$proxy" >/dev/null' EXIT
at=http://$(docker port "$proxy" 3128/tcp)
# code <url>: what the proxy answered to CONNECT, or to a plain request.
connect() { curl -s -o /dev/null -m 20 -x "$at" -w '%{http_connect}' "$1" || true; }
for _ in $(seq 30); do [ "$(connect https://www.cloudflare.com)" = 200 ] && break; sleep 1; done
[ "$(connect https://www.cloudflare.com)" = 200 ] || { docker logs "$proxy" >&2; fail "the bucket host is refused"; }
for url in https://example.com https://evil.www.cloudflare.com https://1.1.1.1 https://www.cloudflare.com:8443; do
  [ "$(connect "$url")" = 403 ] || fail "$url is let through"
done
[ "$(curl -s -o /dev/null -m 20 -x "$at" -w '%{http_code}' http://www.cloudflare.com)" = 403 ] || fail "plain HTTP is let through"
echo "PASS: scanner egress"
