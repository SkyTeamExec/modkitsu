#!/usr/bin/env bash
# Stage 4 "done when": EICAR is rejected, a clean file is published. Runs against
# the compose stack with real ClamAV and yara, and can be run again.
# usage: docker compose -f deploy/compose.yaml up -d --wait --build && deploy/e2e/scan.sh
# Needs curl, jq, python3 and sha512sum.
set -euo pipefail
# shellcheck source=deploy/e2e/lib.sh
. "$(dirname "$0")/lib.sh"

version_field() { api creator GET "$catalog/v1/projects/$project/versions" | jq -r --arg v "$1" ".items[] | select(.id == \$v) | $2"; }
has_status() { [ "$(version_field "$1" .status)" = "$2" ]; }
has_file() { [ "$(version_field "$1" '.files | length')" = 1 ]; }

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

signin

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
