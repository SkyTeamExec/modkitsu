#!/usr/bin/env bash
# Stage 4 "done when": EICAR is rejected, a clean file is published. Runs against
# the compose stack with real ClamAV and yara, and can be run again.
# usage: docker compose -f deploy/compose.yaml up -d --wait --build && deploy/e2e/scan.sh
# Needs curl, jq, python3 and sha512sum.
set -euo pipefail
identity=${IDENTITY_URL:-http://localhost:8081}
catalog=${CATALOG_URL:-http://localhost:8082}
file=${FILE_URL:-http://localhost:8083}
moderation=${MODERATION_URL:-http://localhost:8084}
compose=(docker compose -f "$(dirname "$0")/../compose.yaml")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
run=$(date +%s)

fail() { echo "FAIL: $*" >&2; exit 1; }
step() { echo "== $*"; }

# api <user> <method> <url> [json]: prints the body, fails on an error status.
api() {
  local jar=$work/$1 out code
  out=$(curl -sS -m 60 -b "$jar" -c "$jar" -X "$2" -H "X-CSRF-Token: $(cat "$jar.csrf")" \
    ${4:+-d "$4"} -w '\n%{http_code}' "$3")
  code=${out##*$'\n'}
  out=${out%$'\n'*}
  [ "$code" -lt 300 ] || { echo "$2 $3 -> $code $out" >&2; return 1; }
  printf '%s' "$out"
}
status() { curl -sS -m 10 -o /dev/null -w '%{http_code}' "$@"; }

# login <user> <name>
login() {
  local jar=$work/$1 authorize callback
  authorize=$(curl -sS -c "$jar" -o /dev/null -w '%{redirect_url}' "$identity/v1/auth/github/start")
  callback=$(curl -sS -o /dev/null -w '%{redirect_url}' "$authorize&login=$2")
  curl -sS -b "$jar" -c "$jar" -o /dev/null "$callback"
  : >"$jar.csrf"
  api "$1" GET "$identity/v1/me" | jq -er .csrf_token >"$jar.csrf"
}

totp() {
  python3 -c 'import base64,hashlib,hmac,struct,sys,time
key = base64.b32decode(sys.argv[1] + "=" * (-len(sys.argv[1]) % 8))
mac = hmac.new(key, struct.pack(">Q", int(time.time()) // 30), hashlib.sha1).digest()
print("%06d" % ((struct.unpack(">I", mac[mac[-1] & 15:][:4])[0] & 0x7fffffff) % 1000000))' "$1"
}

# wait_for <description> <command...>
wait_for() {
  local what=$1
  shift
  for _ in $(seq 180); do
    "$@" && return
    sleep 1
  done
  fail "timed out waiting for $what"
}
version_field() { api creator GET "$catalog/v1/projects/$project/versions" | jq -r --arg v "$1" ".items[] | select(.id == \$v) | $2"; }
has_status() { [ "$(version_field "$1" .status)" = "$2" ]; }
has_file() { [ "$(version_field "$1" '.files | length')" = 1 ]; }

# upload <version-number> <path>: sets $version and prints nothing. $code is the
# status of completing the upload.
upload() {
  local number=$1 path=$2 begin size
  version=$(api creator POST "$catalog/v1/projects/$project/versions" \
    "{\"version_number\":\"$number\",\"channel\":\"release\",\"side\":\"both\",\"game_versions\":[\"1.21.4\"],\"loaders\":[\"fabric\"]}" | jq -er .id)
  size=$(wc -c <"$path" | tr -d ' ')
  begin=$(api creator POST "$file/v1/versions/$version/uploads" "{\"filename\":\"mod.jar\",\"size_bytes\":$size,\"primary\":true}")
  curl -sSf -m 60 -o /dev/null -X PUT --data-binary "@$path" -H 'Content-Type:' "$(jq -er .url <<<"$begin")"
  code=$(status -b "$work/creator" -X POST -H "X-CSRF-Token: $(cat "$work/creator.csrf")" \
    "$file/v1/uploads/$(jq -er .id <<<"$begin")/complete")
}

findings() {
  "${compose[@]}" exec -T postgres psql -U modkitsu -d scan -tAc \
    "SELECT DISTINCT f.engine || ':' || f.rule FROM scan_findings f JOIN scans s USING (upload_id) WHERE s.sha512 = '$1'"
}

# rejected <version-number> <path>: submit and expect an automatic rejection.
rejected() {
  local sha
  sha=$(sha512sum "$2" | cut -d' ' -f1)
  upload "$1" "$2"
  if [ "$code" = 422 ]; then
    # An earlier run already had this hash blocked.
    echo "   upload refused: the hash is blocked ($(findings "$sha" | tr '\n' ' '))"
    return
  fi
  [ "$code" = 200 ] || fail "complete = $code"
  wait_for "the file on version $1" has_file "$version"
  api creator POST "$catalog/v1/versions/$version/submit" >/dev/null
  wait_for "rejection of $1" has_status "$version" rejected
  [ "$(status -b "$work/creator" "$catalog/v1/versions/$version/download")" = 404 ] || fail "a rejected version downloads"
  [ "$(status "$public/$sha")" != 200 ] || fail "a rejected file is public"
  findings "$sha" | grep -qi '^clamav:.*eicar' || fail "ClamAV did not name EICAR: $(findings "$sha")"
  echo "   rejected, not downloadable; findings: $(findings "$sha" | tr '\n' ' ')"
}

public=${PUBLIC_FILES_URL:-http://localhost:9000/modkitsu-public}

step "sign in a new creator and an administrator with TOTP"
# The names are new each run: a new creator, and a fresh TOTP enrolment.
login creator "creator$run"
login admin "admin$run"
"${compose[@]}" exec -T identity /app grant-admin "admin$run"
secret=$(api admin POST "$identity/v1/me/mfa/totp" | jq -er .secret)
api admin POST "$identity/v1/me/mfa/totp/confirm" "{\"code\":\"$(totp "$secret")\"}" | jq -er .csrf_token >"$work/admin.csrf.new"
mv "$work/admin.csrf.new" "$work/admin.csrf"
api admin GET "$moderation/v1/moderation/queue" >/dev/null

project=$(api creator POST "$catalog/v1/projects" \
  "{\"slug\":\"e2e-$run\",\"type\":\"mod\",\"title\":\"E2E\",\"summary\":\"End to end\",\"license\":\"MIT\"}" | jq -er .id)

# The EICAR test string is assembled here so that no file in the repository is
# one. The nonce gives each run a new hash for the wrapped copy.
python3 - "$work" "$run" <<'PY'
import sys, zipfile
work, run = sys.argv[1], sys.argv[2]
eicar = "X5O!P%@AP[4\\PZX54(P^)7CC)7}$" + "EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*"
open(work + "/eicar.jar", "w").write(eicar)
with zipfile.ZipFile(work + "/wrapped.jar", "w", zipfile.ZIP_DEFLATED) as z:
    z.writestr("eicar.com", eicar)
    z.writestr("nonce.txt", run)
with zipfile.ZipFile(work + "/clean.jar", "w", zipfile.ZIP_DEFLATED) as z:
    z.writestr("fabric.mod.json", '{"schemaVersion":1,"id":"e2e","version":"1.0.0"}')
    z.writestr("assets/e2e/note.txt", "clean build " + run)
PY

step "EICAR inside a jar is rejected"
rejected 0.0.1 "$work/wrapped.jar"
step "EICAR as the file itself is rejected"
rejected 0.0.2 "$work/eicar.jar"

step "a clean jar of a new creator waits for a moderator"
upload 1.0.0 "$work/clean.jar"
[ "$code" = 200 ] || fail "complete = $code"
wait_for "the file on the clean version" has_file "$version"
api creator POST "$catalog/v1/versions/$version/submit" >/dev/null
wait_for "review of the clean version" has_status "$version" in_review
[ "$(status -b "$work/creator" "$catalog/v1/versions/$version/download")" = 404 ] || fail "downloadable before review"
sha=$(sha512sum "$work/clean.jar" | cut -d' ' -f1)
[ "$(status "$public/$sha")" != 200 ] || fail "public before review"
item=$(api admin GET "$moderation/v1/moderation/queue?limit=100" | jq -er --arg v "$version" '.items[] | select(.version_id == $v) | .id')
echo "   queued as item $item"

step "the moderator approves; it publishes and downloads with the same SHA-512"
api admin POST "$moderation/v1/moderation/items/$item/decision" '{"decision":"approve","reason":"e2e: looks fine"}' >/dev/null
wait_for "publication" has_status "$version" published
api creator PATCH "$catalog/v1/projects/$project" '{"visibility":"public"}' >/dev/null
downloaded() { curl -sSfL -m 30 -o "$work/downloaded.jar" "$catalog/v1/versions/$version/download" 2>/dev/null; }
wait_for "the public copy" downloaded
got=$(sha512sum "$work/downloaded.jar" | cut -d' ' -f1)
[ "$got" = "$sha" ] || fail "downloaded $got, uploaded $sha"
echo "   anonymous download matches: ${sha:0:32}…"

echo "PASS: stage 4"
