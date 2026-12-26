#!/usr/bin/env bash
# A real email end to end: the stack deploy/docker/novu.yaml sets itself up, and a notification
# reaches a mail server over TLS, at the address the sign-in provider confirmed. The rest is
# the compose stack, which must be running. Needs docker, curl, jq and openssl.
# usage: deploy/e2e/email.sh
set -euo pipefail
. "$(dirname "$0")/lib.sh"
root=$(cd "$(dirname "$0")/../.." && pwd)
tls=$work/tls
mkdir -m 755 "$tls"
novu=(docker compose -p modkitsu-novu --env-file "$work/env" -f "$root/deploy/docker/novu.yaml" -f "$work/mail.yaml")
clean() {
  docker network disconnect modkitsu "$("${compose[@]}" ps -q notification)" 2>/dev/null || true
  "${novu[@]}" down -v >/dev/null 2>&1 || true
  "${compose[@]}" up -d --no-deps notification >/dev/null 2>&1 || true # without email again
  rm -rf "$work"
}
trap clean EXIT
docker network inspect modkitsu >/dev/null 2>&1 || docker network create modkitsu >/dev/null

"$root/deploy/docker/env.sh" modkitsu.test | sed -E 's|^NOVU_URL=.*|NOVU_URL=http://novu-api:3000|; s|^SMTP_HOST=.*|SMTP_HOST=mail|' >"$work/env"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 2 -subj /CN=mail \
  -addext subjectAltName=DNS:mail -keyout "$tls/key.pem" -out "$tls/cert.pem" 2>/dev/null
chmod 644 "$tls"/*
cat >"$work/mail.yaml" <<YAML
services:
  mail:
    image: axllent/mailpit:v1.27
    command: [--smtp-tls-cert, /tls/cert.pem, --smtp-tls-key, /tls/key.pem, --smtp-require-starttls, --smtp, "0.0.0.0:587"]
    volumes: ["$tls:/tls:ro"]
    networks: [novu]
    ports: ["127.0.0.1:8025:8025"]
  novu-worker:
    # Novu refuses mail servers on a private network, which this one is on.
    environment: {NODE_EXTRA_CA_CERTS: /tls/cert.pem, NOVU_SAFE_OUTBOUND_ALLOW: mail}
    volumes: ["$tls:/tls:ro"]
YAML

step "Novu sets itself up"
"${novu[@]}" up -d --wait --wait-timeout 170 mail novu-api novu-worker >/dev/null
again=$("${novu[@]}" run --rm account 2>&1) || fail "the account cannot be made twice: $(tail -5 <<<"$again")"
[[ $again == *"account is there"* ]] || fail "no word of the account: $(tail -5 <<<"$again")"
closed=$("${novu[@]}" exec -T novu-api wget -qO- --post-data '{"email":"x@y.test","password":"Aa1-0123456789","firstName":"X","organizationName":"X"}' \
  --header 'content-type: application/json' http://127.0.0.1:3000/v1/auth/register 2>&1 || true)
[[ $closed == *"400"* ]] || fail "anybody can register: $closed"

step "a notification is mailed"
set -a
. <(grep -E '^(NOVU_URL|NOVU_PASSWORD|SMTP_[A-Z]+)=' "$work/env")
NOVU_ACCOUNT=novu@modkitsu.test
set +a
"${compose[@]}" up -d --no-deps notification >/dev/null 2>&1
docker network connect modkitsu "$("${compose[@]}" ps -q notification)"
ready() { [[ $("${compose[@]}" logs --since 5m notification 2>&1) == *"novu is ready"* ]]; }
wait_for "Novu to be ready" ready
login fan "fan$run"
fan=$(api fan GET "$identity/v1/me" | jq -er .id)
sql notification "INSERT INTO deliveries (user_id, channel, dedup_key, kind, message, link, status)
  VALUES ('$fan', 'email', 'e2e-$run', 'security', 'A <b>mod</b> was blocked', '/projects/x', 'pending')" >/dev/null
arrived() { curl -sS http://localhost:8025/api/v1/messages | jq -e '.total == 1' >/dev/null; }
wait_for "the email" arrived
mail=$(curl -sS "http://localhost:8025/api/v1/message/latest")
jq -e --arg to "fan$run@example.test" '.To[0].Address == $to and .From.Address == "no-reply@modkitsu.test"
  and (.HTML | contains("&lt;b&gt;mod")) and (.HTML | contains("http://localhost:8080/projects/x"))' <<<"$mail" >/dev/null ||
  fail "$(jq -c '{To, From, Subject, HTML}' <<<"$mail")"
docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' | grep modkitsu-novu- || true
echo "PASS: email"
