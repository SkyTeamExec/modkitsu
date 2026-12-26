#!/usr/bin/env bash
# Starts or updates ModKitsu with plain Docker Compose: a project per file, the app last.
# Needs deploy/docker/.env, from env.sh. Safe to run again.
# usage: deploy/docker/up.sh [optional stack: storage, novu or observability]...
set -euo pipefail
cd "$(dirname "$0")"
[ -f .env ] || { echo "make .env first: ./env.sh example.com >.env" >&2; exit 1; }
docker network inspect modkitsu >/dev/null 2>&1 || docker network create modkitsu
docker network inspect modkitsu-sealed >/dev/null 2>&1 || docker network create --internal modkitsu-sealed
for stack in postgres redis nats clickhouse meilisearch qdrant embedding clamav imgproxy "$@" app; do
  echo "== $stack"
  # clamd and the model load for minutes; the site works meanwhile, so nothing waits for them.
  wait=--wait
  case $stack in clamav | embedding) wait= ;; esac
  docker compose -p "modkitsu-$stack" --env-file .env -f "$stack.yaml" up -d --remove-orphans $wait
done
