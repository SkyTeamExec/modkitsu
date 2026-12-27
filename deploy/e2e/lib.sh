# Shared by the end-to-end scripts, which source this file: sign-in, API calls
# and uploads against the compose stack, with CLUSTER=1 against k3s, or with STACKS=1
# against the stacks of deploy/docker.
# shellcheck shell=bash
identity=${IDENTITY_URL:-http://localhost:8081}
catalog=${CATALOG_URL:-http://localhost:8082}
file=${FILE_URL:-http://localhost:8083}
moderation=${MODERATION_URL:-http://localhost:8084}
compose=(docker compose -f "$(dirname "$0")/../compose.yaml")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
run=$(date +%s)

# app <service> <args of its binary>: an admin command.
app() {
  if [ -n "${CLUSTER:-}" ]; then
    kubectl -n "${NAMESPACE:-modkitsu}" exec "deploy/$1" -- /app "${@:2}"
  elif [ -n "${STACKS:-}" ]; then
    docker compose -p modkitsu-app exec -T "$1" /app "${@:2}"
  else
    "${compose[@]}" exec -T "$1" /app "${@:2}"
  fi
}
# sql <database> <query>
sql() {
  local psql=(psql -qtAX -v ON_ERROR_STOP=1 -d "$1" -c "$2")
  if [ -n "${CLUSTER:-}" ]; then
    kubectl -n "${NAMESPACE:-modkitsu}" exec pg-1 -c postgres -- "${psql[@]}"
  elif [ -n "${STACKS:-}" ]; then
    docker compose -p modkitsu-postgres exec -T postgres "${psql[@]}" -U modkitsu
  else
    "${compose[@]}" exec -T postgres "${psql[@]}" -U modkitsu
  fi
}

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
# status of completing the upload. $release, if set, is JSON merged into the version.
upload() {
  local number=$1 path=$2 begin size
  version=$(api creator POST "$catalog/v1/projects/$project/versions" "$(jq -n --arg number "$number" --argjson release "${release:-{\}}" \
    '{version_number: $number, channel: "release", side: "both", game_versions: ["1.21.4"], loaders: ["fabric"]} + $release')" | jq -er .id)
  size=$(wc -c <"$path" | tr -d ' ')
  begin=$(api creator POST "$file/v1/versions/$version/uploads" "{\"filename\":\"mod.jar\",\"size_bytes\":$size,\"primary\":true}")
  curl -sSf -m 60 -o /dev/null -X PUT --data-binary "@$path" -H 'Content-Type:' "$(jq -er .url <<<"$begin")"
  code=$(status -b "$work/creator" -X POST -H "X-CSRF-Token: $(cat "$work/creator.csrf")" \
    "$file/v1/uploads/$(jq -er .id <<<"$begin")/complete")
}

# publish_version <version-number> <path>: upload, submit, approve the project if it has not been yet, wait until published.
publish_version() {
  upload "$1" "$2"
  [ "$code" = 200 ] || fail "complete = $code"
  wait_for "the file of $1" has_file "$version"
  api creator POST "$catalog/v1/versions/$version/submit" >/dev/null
  wait_for "the scan of $1" scanned "$version"
  if has_status "$version" in_review; then
    item=$(api admin GET "$moderation/v1/moderation/queue?limit=100" | jq -er --arg v "$version" '.items[] | select(.version_id == $v) | .id')
    api admin POST "$moderation/v1/moderation/items/$item/decision" '{"decision":"approve","reason":"e2e"}' >/dev/null
  fi
  wait_for "publication of $1" has_status "$version" published
}
scanned() { has_status "$1" in_review || has_status "$1" published; }

# signin: a new creator, and a new administrator with TOTP as "admin".
signin() {
  step "sign in a new creator and an administrator with TOTP"
  # The names are new each run: a new creator, and a fresh TOTP enrolment.
  login creator "creator$run"
  login admin "admin$run"
  app identity grant-admin "admin$run"
  secret=$(api admin POST "$identity/v1/me/mfa/totp" | jq -er .secret)
  api admin POST "$identity/v1/me/mfa/totp/confirm" "{\"code\":\"$(totp "$secret")\"}" | jq -er .csrf_token >"$work/admin.csrf.new"
  mv "$work/admin.csrf.new" "$work/admin.csrf"
  api admin GET "$moderation/v1/moderation/queue" >/dev/null
}
