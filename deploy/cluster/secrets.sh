#!/usr/bin/env bash
# Create every Secret the services read, from one dotenv stream of the values only
# you know (deploy/.env.example). Database URLs come from the passwords install.sh
# made. Safe to run again; nothing is written to disk.
# usage: infisical export --env=prod --format=dotenv | deploy/cluster/secrets.sh
#    or: deploy/cluster/secrets.sh < values.env
set -euo pipefail
ns=${NAMESPACE:-modkitsu}
export KUBECONFIG=${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}

declare -A v
while IFS= read -r line || [ -n "$line" ]; do
  [[ ${line%$'\r'} =~ ^(export[[:space:]]+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$ ]] || continue
  name=${BASH_REMATCH[2]} value=${BASH_REMATCH[3]}
  # Infisical exports KEY='value'; kubectl would keep the quotes.
  [[ $value =~ ^\'(.*)\'$ || $value =~ ^\"(.*)\"$ ]] && value=${BASH_REMATCH[1]}
  v[$name]=$value
done

missing=
for name in PUBLIC_URL PUBLIC_FILES_URL IMAGES_URL IDENTITY_KEY S3_ENDPOINT S3_ACCESS_KEY S3_SECRET_KEY \
  S3_QUARANTINE_BUCKET S3_PUBLIC_BUCKET SCAN_S3_ACCESS_KEY SCAN_S3_SECRET_KEY MEILI_KEY CLICKHOUSE_PASSWORD \
  INGEST_TOKEN IMGPROXY_KEY IMGPROXY_SALT; do
  [ -n "${v[$name]:-}" ] || missing+=" $name"
done
[ -z "$missing" ] || { echo "missing:$missing" >&2; exit 1; }

# password <secret>
password() { kubectl -n "$ns" get secret "$1" -o jsonpath='{.data.password}' | base64 -d; }

# put <secret> <NAME or NAME=value>...: a NAME without "=" is copied from the input if set.
put() {
  local secret=$1 pair
  shift
  for pair; do
    case $pair in
      *=*) printf '%s\n' "$pair" ;;
      *) [ -z "${v[$pair]:-}" ] || printf '%s=%s\n' "$pair" "${v[$pair]}" ;;
    esac
  done |
    kubectl -n "$ns" create secret generic "$secret" --from-env-file=/dev/stdin --dry-run=client -o yaml |
    kubectl apply -f -
}

# service <name> <owner secret> <app secret> <NAME>...: "<name>-env" holds the runtime
# role, which serves; "<name>-migrate-env" the owner, which only migrates.
service() {
  local name=$1 owner=$2 app=$3 ownerpw apppw
  shift 3
  ownerpw=$(password "$owner")
  apppw=$(password "$app")
  put "$name-env" "DATABASE_URL=postgres://${name}_app:$apppw@$db_host:5432/$name" \
    NATS_URL=nats://nats:4222 REDIS_URL=redis://redis:6379 "$@"
  put "$name-migrate-env" "DATABASE_URL=postgres://$name:$ownerpw@$db_host:5432/$name"
}
# db <name> <NAME>...
db() { service "$1" "pg-$1" "pg-$1-app" "${@:2}"; }

site=${v[PUBLIC_URL]%/}
# Another host only during a restore (docs/runbooks/restore.md).
db_host=${v[DB_HOST]:-pg-rw}
files=${v[PUBLIC_FILES_URL]%/}
service ping pg-app pg-ping-app
db identity IDENTITY_KEY OFFLINE_LEASE_KEY "PUBLIC_URL=$site" "WEB_URL=$site" GITHUB_CLIENT_ID GITHUB_CLIENT_SECRET \
  DISCORD_CLIENT_ID DISCORD_CLIENT_SECRET GITHUB_AUTH_URL GITHUB_TOKEN_URL GITHUB_USER_URL \
  DISCORD_AUTH_URL DISCORD_TOKEN_URL DISCORD_USER_URL GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET \
  GITLAB_CLIENT_ID GITLAB_CLIENT_SECRET GITLAB_AUTH_URL GITLAB_TOKEN_URL GITLAB_USER_URL \
  MICROSOFT_CLIENT_ID MICROSOFT_CLIENT_SECRET MODRINTH_CLIENT_ID MODRINTH_CLIENT_SECRET STEAM_API_KEY
db catalog "PUBLIC_FILES_URL=$files"
db file S3_ENDPOINT S3_PUBLIC_ENDPOINT S3_REGION S3_ACCESS_KEY S3_SECRET_KEY S3_QUARANTINE_BUCKET \
  S3_PUBLIC_BUCKET "S3_CORS_ORIGIN=$site" MAX_UPLOAD_BYTES
# The scanner gets a key that only reads the quarantine bucket.
db scan S3_ENDPOINT S3_REGION S3_QUARANTINE_BUCKET "S3_ACCESS_KEY=${v[SCAN_S3_ACCESS_KEY]}" \
  "S3_SECRET_KEY=${v[SCAN_S3_SECRET_KEY]}" SCAN_MAX_BYTES SCAN_TIMEOUT
db moderation
db search MEILI_KEY CURSEFORGE_API_KEY MINESKIN_API_KEY
db community
db notification "WEB_URL=$site" NOVU_URL NOVU_API_KEY SMTP_HOST SMTP_PORT SMTP_USER SMTP_PASSWORD SMTP_FROM
db analytics CLICKHOUSE_PASSWORD INGEST_TOKEN
db revenue
db fleet "PUBLIC_URL=$site" PAYPAL_CLIENT_ID PAYPAL_CLIENT_SECRET PAYPAL_WEBHOOK_ID PAYPAL_MODE
put realtime-env "WEB_URL=$site"
put web-env "ORIGIN=$site" IMAGES_URL "UPLOADS_URL=${v[S3_PUBLIC_ENDPOINT]:-${v[S3_ENDPOINT]}}" \
  IMGPROXY_KEY IMGPROXY_SALT INGEST_TOKEN
put imgproxy-env IMGPROXY_KEY IMGPROXY_SALT "IMGPROXY_URL_REPLACEMENTS=own:=$files/img/" \
  "IMGPROXY_ALLOWED_SOURCES=$files/img/,https://" IMGPROXY_ALLOW_PRIVATE_SOURCE_ADDRESSES=false
# imgproxy answers on the image domain only, never on the site's.
images_host=${v[IMAGES_URL]#*://}
images_host=${images_host%%[:/]*}
kubectl -n "$ns" apply -f - <<YAML
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: imgproxy}
spec:
  parentRefs: [{name: modkitsu}]
  hostnames: [$images_host]
  rules: [{backendRefs: [{name: imgproxy, port: 80}]}]
YAML
