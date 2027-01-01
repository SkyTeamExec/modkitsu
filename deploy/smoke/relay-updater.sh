#!/usr/bin/env bash
# The updater that the admin page writes: does it swap the relay for a newer image, also under a project
# name of a deploy tool and after its folder was replaced? Needs Docker and bun; takes a minute.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
image=localhost:5055/relay:latest
down() { docker compose -p tool-named -f "$work/stack/docker-compose.yml" down -v >/dev/null 2>&1 || true; docker rm -f relay-registry >/dev/null 2>&1 || true; rm -rf "$work"; }
trap down EXIT
docker run -d --name relay-registry -p 127.0.0.1:5055:5000 registry:2 >/dev/null
push() { printf 'FROM busybox\nRUN echo %s > /version\nENTRYPOINT ["sh","-c","sleep 3600","--"]\n' "$1" | docker build -qt "$image" - >/dev/null && sleep 2 && docker push -q "$image" >/dev/null; }
push v1
mkdir "$work/stack"
(cd "$root/web" && "${BUN:-bun}" -e "import {setup} from './src/lib/relay.ts'; console.log(setup('https://example.test','relay.test:25599','CODE').compose)") |
  sed -n '/^cat > compose.yaml/,/^EOF/p' | sed '1d;$d' |
  sed "s|image: ghcr.io.*|image: $image|; s|3600 + \$\$RANDOM % 3600|5|" >"$work/stack/docker-compose.yml"
docker compose -p tool-named -f "$work/stack/docker-compose.yml" up -d --quiet-pull
# The folder is replaced, as a deploy does it.
cp -r "$work/stack" "$work/new" && rm -rf "$work/stack" && mv "$work/new" "$work/stack"
push v2
for _ in $(seq 60); do
  [ "$(docker exec modkitsu-relay cat /version 2>/dev/null)" = v2 ] && break
  sleep 2
done
docker logs modkitsu-relay-updater 2>&1 | tail -5
[ "$(docker exec modkitsu-relay cat /version)" = v2 ]
[ "$(docker ps -q --filter name=modkitsu-relay | wc -l)" = 2 ]
echo "PASS: relay updater"
