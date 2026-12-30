#!/usr/bin/env bash
# The server platform through the gateway: a throwaway machine joins as a node,
# then a real Minecraft server is made, followed, managed and removed. For a test
# stack only: it opens the platform and makes an administrator.
# usage: docker compose -f deploy/compose.yaml up -d --wait --build envoy web fleet moderation && deploy/e2e/fleet.sh
set -euo pipefail
# shellcheck source=deploy/e2e/lib.sh
. "$(dirname "$0")/lib.sh"
root=$(cd "$(dirname "$0")/../.." && pwd)
gate=${GATEWAY_URL:-http://localhost:8080}
machine=modkitsu-e2e-node
trap 'rm -rf "$work"; docker rm -f -v $machine >/dev/null 2>&1 || true' EXIT

step "sign in an administrator and a node owner, both with two-factor"
signin
secret=$(api creator POST "$identity/v1/me/mfa/totp" | jq -er .secret)
api creator POST "$identity/v1/me/mfa/totp/confirm" "{\"code\":\"$(totp "$secret")\"}" | jq -er .csrf_token >"$work/creator.csrf.new"
mv "$work/creator.csrf.new" "$work/creator.csrf"

# The gateway takes a moment to find a container that was just made again.
found() { [ "$(status "$gate/v1/nodes")" = 401 ]; }
wait_for "the gateway" found

step "open the platform"
api admin PUT "$gate/v1/admin/fleet/settings" '{"open":true}' >/dev/null

step "the gateway serves the installer, the agent and the pages"
for path in /agent.sh /agent/modkitsu-agent-linux-amd64 /agent/modkitsu-agent-linux-arm64 /server-list; do
  [ "$(status "$gate$path")" = 200 ] || fail "$path = $(status "$gate$path")"
done
[ "$(status "$gate/v1/nodes")" = 401 ] || fail "nodes are not for strangers"

step "add a machine as a node"
docker build -q -t modkitsu-node-e2e "$root/deploy/e2e/node" >/dev/null
docker rm -f -v $machine >/dev/null 2>&1 || true
docker run -d --name $machine --privileged --network "${COMPOSE_NETWORK:-modkitsu_default}" --tmpfs /run modkitsu-node-e2e >/dev/null
booted() { case $(docker exec $machine systemctl is-system-running 2>/dev/null) in running | degraded) ;; *) return 1 ;; esac; }
wait_for "systemd" booted
# The installer takes plain HTTP from its own machine only.
docker exec -d $machine socat TCP-LISTEN:8080,bind=127.0.0.1,fork,reuseaddr TCP:envoy:8080
command=$(api creator POST "$gate/v1/nodes/enrollments" | jq -er .command)
docker exec $machine sh -c "${command//sudo /}" >/dev/null
online() { [ "$(api creator GET "$gate/v1/nodes" | jq -r '.items[0].online')" = true ]; }
wait_for "the node to come online" online
node=$(api creator GET "$gate/v1/nodes" | jq -er '.items[0].id')

step "make and start a server"
version=$(api creator GET "$gate/v1/loaders/paper/versions" | jq -er '[.items[] | select(.stable)][0].id')
server=$(api creator POST "$gate/v1/servers" "{\"node_id\":\"$node\",\"name\":\"e2e\",\"loader\":\"paper\",\"game_version\":\"$version\",\
\"runtime\":\"native\",\"memory_mb\":1536,\"port\":25570,\"eula\":true,\"properties\":{\"view-distance\":\"3\"}}" | jq -er .id)
is() { [ "$(api creator GET "$gate/v1/servers/$server" | jq -r .status)" = "$1" ]; }
wait_for "the install" is stopped
api creator POST "$gate/v1/servers/$server/power" '{"action":"start"}' >/dev/null
wait_for "the server to run" is running

step "follow the console through the gateway and type a command"
curl -sS -N -m 25 -b "$work/creator" "$gate/v1/servers/$server/console" >"$work/console" &
follow=$!
sleep 3
api creator POST "$gate/v1/servers/$server/console" '{"line":"say modkitsu-e2e"}' >/dev/null
echoed() { grep -q '\[Server\] modkitsu-e2e' "$work/console"; }
wait_for "the echo of the command" echoed
kill $follow 2>/dev/null || true

step "upload, list, download and delete a file"
head -c 3000000 /dev/urandom >"$work/up.bin"
curl -sSf -m 120 -b "$work/creator" -X PUT --data-binary "@$work/up.bin" -H "X-CSRF-Token: $(cat "$work/creator.csrf")" \
  "$gate/v1/servers/$server/files/content?path=up.bin" >/dev/null
[ "$(api creator GET "$gate/v1/servers/$server/files" | jq '.items[] | select(.name == "up.bin") | .size')" = 3000000 ] || fail "up.bin is not listed"
curl -sSf -m 120 -b "$work/creator" -o "$work/down.bin" "$gate/v1/servers/$server/files/content?path=up.bin"
cmp "$work/up.bin" "$work/down.bin" || fail "the download differs"
api creator POST "$gate/v1/servers/$server/files" '{"op":"delete","paths":["up.bin"]}' >/dev/null

step "the web pages show it"
for path in /servers /servers/new "/servers/$server"{,/console,/content,/files,/settings,/members} "/nodes/$node"{,/people,/settings} /nodes; do
  code=$(curl -sS -m 30 -b "$work/creator" -o "$work/page" -w '%{http_code}' "$gate$path")
  [ "$code" = 200 ] || fail "page $path = $code"
done
grep -q "Home\|e2e\|$machine" "$work/page" || fail "the nodes page shows no node"
for path in /admin/fleet{,/machines,/plans,/relays}; do
  [ "$(status -b "$work/admin" "$gate$path")" = 200 ] || fail "page $path"
done

step "stop and remove"
api creator POST "$gate/v1/servers/$server/power" '{"action":"stop"}' >/dev/null
wait_for "the server to stop" is stopped
api creator DELETE "$gate/v1/servers/$server" >/dev/null
gone() { [ "$(api creator GET "$gate/v1/servers" | jq '.items | length')" = 0 ]; }
wait_for "the server to be gone" gone
api creator DELETE "$gate/v1/nodes/$node" >/dev/null
echo "e2e ok: fleet"
