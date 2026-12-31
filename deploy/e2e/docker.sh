#!/usr/bin/env bash
# The stacks of deploy/docker as Dokploy runs them: every file parsed and written
# again the way it does, Traefik in front with TLS, then upload to download through
# it. Never run it on a server with real data: it signs anyone in as anyone.
# usage: deploy/e2e/docker.sh [check|up|test]...   (all three without arguments)
# Needs docker, bun, curl, jq, python3, openssl and sudo; TAG picks the images.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
dir=${DOCKER_E2E_DIR:-/tmp/modkitsu-docker-e2e}
site=modkitsu.test
infra="postgres redis nats clickhouse meilisearch qdrant embedding clamav imgproxy storage"
mkdir -p "$dir"
fail() { echo "FAIL: $*" >&2; exit 1; }
step() { echo "== $*"; }

# What Dokploy does to a raw file (packages/server/src/utils/docker/domain.ts), and
# for this test only: a fake OAuth provider, and imgproxy trusting the test CA's site.
convert() {
  (cd "$dir" && { [ -d node_modules/yaml ] || bun add yaml >/dev/null 2>&1; })
  cat >"$dir/convert.ts" <<'TS'
import { parse, stringify } from 'yaml';
const [root, out, site] = process.argv.slice(2);
const read = async (f: string) => parse(await Bun.file(`${root}/deploy/${f}`).text(), { maxAliasCount: 10000, merge: true });
const http = (envoy: any) =>
	envoy.static_resources.listeners[0].filter_chains[0].filters[0].typed_config.route_config.virtual_hosts.find((h: any) => h.name === 'modkitsu').routes;
const names = (envoy: any) =>
	JSON.parse(JSON.stringify(envoy.static_resources.clusters.filter((c: any) => c.name !== 'imgproxy')).replaceAll('.modkitsu"', '"'));
const [dev, app] = [await read('dev/envoy.yaml'), await read('docker/app.yaml')];
const own = parse(app.services.envoy.command.at(-1));
for (const part of [http, names])
	if (!Bun.deepEquals(part(dev), part(own))) throw new Error('deploy/docker/app.yaml and deploy/dev/envoy.yaml route differently');
const domains: Record<string, [string, string, number][]> = {
	app: [['envoy', site!, 80], ['envoy', `img.${site}`, 80]],
	storage: [['rustfs', `files.${site}`, 9000]]
};
for await (const file of new Bun.Glob('*.yaml').scan(`${root}/deploy/docker`)) {
	const name = file.replace('.yaml', '');
	const stack = await read(`docker/${file}`);
	(domains[name] ?? []).forEach(([service, host, port], i) => {
		const id = `modkitsu-${name}-${i}`;
		const s = stack.services[service];
		s.labels = [
			...(s.labels ?? []), 'traefik.enable=true', 'traefik.docker.network=dokploy-network',
			`traefik.http.routers.${id}.rule=Host(\`${host}\`)`, `traefik.http.routers.${id}.entrypoints=websecure`,
			`traefik.http.routers.${id}.tls=true`, `traefik.http.routers.${id}.service=${id}`,
			`traefik.http.services.${id}.loadbalancer.server.port=${port}`
		];
		s.networks = [...new Set([...s.networks, 'dokploy-network', 'default'])];
		stack.networks['dokploy-network'] = { external: true };
	});
	if (name === 'app')
		Object.assign(stack.services.identity.environment, {
			GITHUB_CLIENT_ID: 'fake-client', GITHUB_CLIENT_SECRET: 'fake-secret',
			GITHUB_AUTH_URL: 'http://localhost:9096/authorize',
			GITHUB_TOKEN_URL: 'http://fakeoauth:9096/token', GITHUB_USER_URL: 'http://fakeoauth:9096/github/user'
		});
	if (name === 'imgproxy')
		Object.assign(stack.services.imgproxy.environment, {
			IMGPROXY_IGNORE_SSL_VERIFICATION: 'true', IMGPROXY_ALLOW_PRIVATE_SOURCE_ADDRESSES: 'true'
		});
	await Bun.write(`${out}/${name}/docker-compose.yml`, stringify(stack, { lineWidth: 1000 }));
}
TS
  (cd "$dir" && bun convert.ts "$root" "$dir" "$site")
}

check() {
  step "every file is valid, before and after Dokploy rewrites it; the routes match"
  convert
  "$root/deploy/docker/env.sh" "$site" >"$dir/check.env"
  local f
  for f in "$root"/deploy/docker/*.yaml "$dir"/*/docker-compose.yml; do
    docker compose --env-file "$dir/check.env" -f "$f" config -q || fail "$f"
  done
}

up() {
  convert
  [ -f "$dir/.env" ] || { "$root/deploy/docker/env.sh" "$site" && echo "TAG=${TAG:-latest}" && echo "PULL_POLICY=missing"; } >"$dir/.env"
  local n
  for n in modkitsu dokploy-network; do docker network inspect "$n" >/dev/null 2>&1 || docker network create "$n" >/dev/null; done
  docker network inspect modkitsu-sealed >/dev/null 2>&1 || docker network create --internal modkitsu-sealed >/dev/null
  if [ ! -f "$dir/tls.crt" ]; then
    openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=$site" -addext "subjectAltName=DNS:$site,DNS:*.$site" \
      -keyout "$dir/tls.key" -out "$dir/tls.crt" 2>/dev/null
    printf 'tls:\n  stores:\n    default:\n      defaultCertificate: {certFile: /tls.crt, keyFile: /tls.key}\n' >"$dir/tls.yaml"
  fi
  grep -q "files.$site" /etc/hosts || echo "127.0.0.1 $site img.$site files.$site" | sudo tee -a /etc/hosts >/dev/null
  step "Traefik as Dokploy sets it up, and the fake OAuth provider"
  docker rm -f e2e-traefik e2e-fakeoauth >/dev/null 2>&1 || true
  docker run -d --name e2e-traefik --network dokploy-network -p 443:443 -v /var/run/docker.sock:/var/run/docker.sock:ro \
    -v "$dir/tls.yaml:/tls.yaml:ro" -v "$dir/tls.crt:/tls.crt:ro" -v "$dir/tls.key:/tls.key:ro" traefik:v3.6 \
    --providers.docker.exposedByDefault=false --providers.docker.network=dokploy-network --providers.file.filename=/tls.yaml \
    --entrypoints.websecure.address=:443 >/dev/null
  # imgproxy finds the files' domain here, as it would through DNS.
  docker network connect --alias "files.$site" modkitsu e2e-traefik
  docker build -q -t e2e-fakeoauth -f "$root/deploy/dev/fakeoauth/Dockerfile" "$root" >/dev/null
  docker run -d --name e2e-fakeoauth --network modkitsu --network-alias fakeoauth -e HTTP_ADDR=:9096 -p 127.0.0.1:9096:9096 e2e-fakeoauth >/dev/null
  # Another app of the same server, with a service of the same name.
  docker rm -f e2e-decoy >/dev/null 2>&1 || true
  docker run -d --name e2e-decoy --network dokploy-network --network-alias web --network-alias identity nginx:alpine >/dev/null
  local s
  for s in ${STACK_LIST:-$infra app}; do
    step "stack $s"
    (cd "$dir/$s" && cp ../.env .env && docker compose -p "modkitsu-$s" -f docker-compose.yml up -d --quiet-pull --build --remove-orphans)
  done
  [ -n "${STACK_LIST:-}" ] || docker compose -p modkitsu-app exec -T file /app setup-storage
}

test_all() {
  local base=https://$site i before
  export CURL_CA_BUNDLE=$dir/tls.crt STACKS=1
  step "the site, and nothing else, on each host"
  code() { curl -sS -m 10 -o /dev/null -w '%{http_code}' "$@"; }
  # Dokploy does not wait for the containers either.
  for i in $(seq 60); do
    [ "$(code "$base/") $(code "$base/v1/me") $(code "https://files.$site/health")" = "200 401 200" ] && break
    sleep 2
  done
  for i in $(seq 10); do "$root/deploy/smoke/web.sh" "$base" >/dev/null; done # never the decoy
  [ "$(curl -sS -m 10 "https://img.$site/health")" = "imgproxy is running" ] || fail "imgproxy does not answer on its host"
  [ "$(code "$base/health")" = 404 ] || fail "imgproxy answers on the site's host"
  [ "$(code -H 'Host: other.test' http://127.0.0.1:8080/)" = 404 ] || fail "Envoy answers for an unknown host"
  [ "$(code "$base/v1/me")" = 401 ] || fail "/v1 does not reach a service"

  step "a browser may upload from the site, and from no other"
  cors() {
    curl -sS -m 10 -o /dev/null -D - -X OPTIONS -H "Origin: $1" -H 'Access-Control-Request-Method: PUT' \
      -H 'Access-Control-Request-Headers: content-type' "https://files.$site/modkitsu-quarantine/uploads/x" |
      tr -d '\r' | sed -n 's/^access-control-allow-origin: //Ip'
  }
  [ "$(cors "$base")" = "$base" ] || fail "the store refuses uploads from the site"
  [ -z "$(cors https://other.test)" ] || fail "the store takes uploads from another site: $(cors https://other.test)"
  curl -sS -D - -o /dev/null "$base/" | grep -i '^content-security-policy:' | grep -q "connect-src[^;]*https://files.$site" ||
    fail "the site's own policy forbids the upload"
  [ "$(code "https://files.$site/modkitsu-quarantine/")" = 403 ] || fail "the quarantine is not private"

  step "a visitor cannot choose the address that is rate limited"
  for i in 1 2 3; do code -H 'X-Forwarded-For: 203.0.113.9' -H 'X-Real-IP: 203.0.113.9' "$base/v1/search?q=a" >/dev/null; done
  before=$(docker compose -p modkitsu-redis exec -T redis redis-cli --scan)
  [ -n "$before" ] || fail "no rate limit counters in Redis"
  ! grep -q '203\.0\.113\.9' <<<"$before" || fail "the visitor's own header was believed: $before"

  step "the scanner has no way out"
  ! docker compose -p modkitsu-app exec -T scan wget -q -T 5 -O /dev/null http://1.1.1.1 2>/dev/null || fail "scan reaches the internet"
  ! docker compose -p modkitsu-app exec -T scan sh -c 'https_proxy=http://scan-egress:3128 wget -q -T 5 -O /dev/null https://example.com' 2>/dev/null ||
    fail "scan reaches the internet through its proxy"

  step "a role serves its own database only"
  ! docker compose -p modkitsu-postgres exec -T postgres psql -U modkitsu -d catalog -qtAc 'SET ROLE identity_app; SELECT 1 FROM projects LIMIT 1' >/dev/null 2>&1 ||
    fail "identity_app reads catalog"
  [ "$(docker compose -p modkitsu-postgres exec -T postgres psql -U modkitsu -d catalog -qtAc "SELECT has_database_privilege('identity_app', 'catalog', 'CONNECT')")" = f ] ||
    fail "identity_app may connect to catalog"

  step "upload, scan, review and download"
  export IDENTITY_URL=$base CATALOG_URL=$base FILE_URL=$base MODERATION_URL=$base SEARCH_URL=$base \
    PUBLIC_FILES_URL=https://files.$site/modkitsu-public
  for i in $(seq 120); do docker compose -p modkitsu-clamav ps --format '{{.Health}}' | grep -q '^healthy' && break; sleep 5; done
  "$root/deploy/e2e/scan.sh"
  echo "PASS: docker"
}

[ $# -gt 0 ] || set -- check up test
for part; do
  case $part in
    check) check ;;
    up) up ;;
    test) test_all ;;
    *) fail "unknown part $part" ;;
  esac
done
