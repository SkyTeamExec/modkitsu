#!/usr/bin/env bash
# Development only: registers an account in the local Novu of the "novu" compose
# profile and prints the API key of its Development environment.
# usage: deploy/dev/novu-key.sh [novu-url]   (needs curl and jq)
set -euo pipefail
url=${1:-http://localhost:3100}
post() { curl -sS --fail-with-body -H 'Content-Type: application/json' "$@"; }
# DEV ONLY: a throwaway account that exists in the local database alone.
account='{"email":"dev@modkitsu.test","password":"Dev-only-novu-1!","firstName":"Dev","lastName":"Only","organizationName":"ModKitsu"}'
token=$(post -d "$account" "$url/v1/auth/register" 2>/dev/null | jq -er .data.token) ||
  token=$(post -d "$account" "$url/v1/auth/login" | jq -er .data.token)
curl -sS --fail-with-body -H "Authorization: Bearer $token" "$url/v1/environments" |
  jq -er '.data[] | select(.name == "Development") | .apiKeys[0].key'
