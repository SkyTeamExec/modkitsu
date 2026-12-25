#!/usr/bin/env bash
# Load test of the compose stack; see README.md.
# usage: deploy/load/run.sh up | seed | index | k6 | down      (events: seed only the analytics part)
#   PROJECTS (1000000), EVENTS (100000000), STATS_PROJECTS (50000), DURATION (5m), LOAD_OUT (/tmp/modkitsu-load), SMALL_DISK=1 for index, ONLY=search|reads for k6
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
export LOAD_OUT=${LOAD_OUT:-/tmp/modkitsu-load}
projects=${PROJECTS:-1000000} events=${EVENTS:-100000000} stats=${STATS_PROJECTS:-50000}
mkdir -p "$LOAD_OUT"
compose=(docker compose -p modkitsu-load -f "$here/../compose.yaml" -f "$here/compose.yaml")
services=(identity catalog search analytics envoy)

sql() { "${compose[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -q -U modkitsu -d "$@"; }
ch() { "${compose[@]}" exec -T clickhouse clickhouse-client -u analytics --password dev-only-clickhouse-password -d analytics "$@"; }
ip() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$("${compose[@]}" ps -q "$1")" | cut -d' ' -f1; }
step() { echo "== $(date +%T) $*"; }

up() {
  sed 's/use_remote_address: true.*/use_remote_address: false # load test/' "$here/../dev/envoy.yaml" >"$LOAD_OUT/envoy.yaml"
  grep -q 'use_remote_address: false' "$LOAD_OUT/envoy.yaml"
  "${compose[@]}" up -d --build --wait "${services[@]}"
}

# seed fills catalog and analytics; index fills the search engines from catalog.
seed() {
  [ -z "$(sql catalog -tAc 'SELECT 1 FROM projects LIMIT 1')" ] || { echo "already seeded: run.sh down first" >&2; exit 1; }
  step "catalog: $projects projects"
  sql catalog -v projects="$projects" <"$here/seed/catalog.sql"
  events
}

events() {
  step "analytics: $events events in ClickHouse, rollups of $stats projects in PostgreSQL"
  for _ in $(seq 60); do
    ch -q 'EXISTS TABLE view_events' | grep -q 1 && break
    sleep 1
  done
  # In tenths, so one insert stays small.
  for part in $(seq 10); do
    ch --multiquery --param_projects="$projects" --param_downloads=$((events * 3 / 100)) \
      --param_views=$((events * 7 / 100)) <"$here/seed/events.sql"
    step "events: $part of 10"
  done
  # Merged parts stay for minutes and can fill the disk: drop them at once.
  for table in download_events view_events; do ch -q "ALTER TABLE $table MODIFY SETTING old_parts_lifetime = 1"; done
  sleep 60
  sql analytics -v projects=$((stats < projects ? stats : projects)) <"$here/seed/analytics.sql"
  sizes
}

index() {
  [ -n "$(docker compose -p modkitsu-load ps -q meilisearch)" ] && [ -n "$(docker compose -p modkitsu-load ps -q qdrant)" ] ||
    { echo "the engines are not running: run.sh up first" >&2; exit 1; }
  # A run that emptied the catalog and then failed left the export to use again.
  if [ -n "$(sql catalog -tAc 'SELECT 1 FROM projects LIMIT 1')" ]; then
    step "search: export the documents"
    sql catalog -c "COPY (SELECT doc FROM load_documents) TO STDOUT" | gzip -1 >"$LOAD_OUT/documents.gz"
  fi
  # On a disk too small for everything, the other data makes room for the indexes.
  if [ -n "${SMALL_DISK:-}" ]; then
    sql catalog -c "TRUNCATE projects CASCADE"
    sql analytics -c "TRUNCATE daily_stats"
    for table in download_events view_events; do ch -q "TRUNCATE TABLE $table"; done
  fi
  step "search: let the service create its indexes"
  sql search -c "INSERT INTO pending (project_id) VALUES (uuidv7())"
  for _ in $(seq 120); do
    [ "$(sql search -tAc 'SELECT count(*) FROM pending')" = 0 ] && break
    sleep 1
  done
  step "search: bulk import into Meilisearch and Qdrant (random unit vectors)"
  python3 -c 'import numpy' 2>/dev/null || pip install -q numpy
  gzip -dc "$LOAD_OUT/documents.gz" |
    MEILI_URL="http://$(ip meilisearch):7700" QDRANT_URL="http://$(ip qdrant):6333" python3 "$here/seed/engines.py"
  rm "$LOAD_OUT/documents.gz"
  sizes
}

sizes() {
  step "sizes"
  sql ping -tAc "SELECT datname, pg_size_pretty(pg_database_size(datname)) FROM pg_database WHERE datname IN ('catalog','analytics')"
  ch -q "SELECT table, sum(rows), formatReadableSize(sum(bytes_on_disk)) FROM system.parts WHERE active AND database = 'analytics' GROUP BY table"
  sql catalog -tAc "SELECT (SELECT count(*) FROM projects) p, (SELECT count(*) FROM versions) v, (SELECT count(*) FROM version_files) f,
    (SELECT count(*) FROM version_loaders) l, (SELECT count(*) FROM version_game_versions) g"
  docker system df -v | grep -E 'modkitsu-load_|VOLUME NAME' || true
  docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}'
  df -h / | tail -1
}

# fixtures writes what k6 needs to know of the data, and signs in the users who read stats.
fixtures() {
  local base=http://localhost:8080 sessions=() jar=$LOAD_OUT/jar authorize callback user i
  # Each user is on the team of up to 1000 projects of their own; k6.js counts the same way.
  local per=$((projects / 10 < 1000 ? projects / 10 : 1000))
  for i in $(seq 10); do
    rm -f "$jar"
    authorize=$(curl -sS -c "$jar" -o /dev/null -w '%{redirect_url}' "$base/v1/auth/github/start")
    callback=$(curl -sS -o /dev/null -w '%{redirect_url}' "${authorize/fakeoauth:9096/localhost:9096}&login=load$i")
    curl -sS -b "$jar" -c "$jar" -o /dev/null "${callback/localhost:8080/localhost:8081}"
    user=$(curl -sSf -b "$jar" "$base/v1/me" | jq -er .id)
    sql catalog -v user="$user" -v from=$(((i - 1) * per + 1)) -v to=$((i * per)) <<'SQL'
INSERT INTO project_members (project_id, user_id, role, accepted)
SELECT id, :'user', 'maintainer', true FROM projects
WHERE id IN (SELECT format('00000000-0000-7000-8000-%s', lpad(to_hex(i), 12, '0'))::uuid FROM generate_series(:from, :to) i)
ON CONFLICT DO NOTHING;
SQL
    sessions+=("$(awk '$6 == "__Host-session" {print $7}' "$jar")")
  done
  sql catalog -tAc "SELECT json_build_object(
    'projects', (SELECT count(*) FROM projects),
    'cursors', (SELECT json_agg(translate(rtrim(replace(encode(convert_to(
        to_char(updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"') || ' ' || id, 'UTF8'), 'base64'), E'\n', ''), '='), '+/', '-_'))
      FROM (SELECT updated_at, id FROM projects TABLESAMPLE bernoulli (100) WHERE visibility = 'public' ORDER BY random() LIMIT 2000) c),
    'hashes', (SELECT json_agg(sha512) FROM (SELECT sha512 FROM version_files f JOIN versions v ON v.id = f.version_id
      WHERE v.status = 'published' ORDER BY random() LIMIT 2000) h))" |
    jq -c --args '. + {sessions: $ARGS.positional}' "${sessions[@]}" >"$LOAD_OUT/fixtures.json"
  chmod 644 "$LOAD_OUT/fixtures.json"
}

k6() {
  if [ "${ONLY:-}" = search ]; then
    jq -n --argjson n "$projects" '{projects: $n, cursors: [], hashes: [], sessions: []}' >"$LOAD_OUT/fixtures.json"
  else
    fixtures
  fi
  cp "$here/k6.js" "$LOAD_OUT/k6.js"
  sql ping -c "ALTER SYSTEM SET log_min_duration_statement = 100" -c "SELECT pg_reload_conf()" >/dev/null
  local run=(docker run --rm --network host --name modkitsu-k6 -e ONLY="${ONLY:-}" -v "$LOAD_OUT:/load" grafana/k6:1.4.0 run --quiet)
  step "warm up"
  "${run[@]}" -e DURATION=1m /load/k6.js >"$LOAD_OUT/warmup.log" 2>&1 || true
  step "measure for ${DURATION:-5m}"
  : >"$LOAD_OUT/cpu.log"
  (while sleep 10; do docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}}' >>"$LOAD_OUT/cpu.log"; done) &
  local watcher=$! since code=0
  since=$(date -u +%FT%TZ)
  "${run[@]}" -e DURATION="${DURATION:-5m}" /load/k6.js || code=$?
  kill "$watcher"
  step "CPU, percent of one core (mean, max) and memory"
  awk '{c=$2+0; s[$1]+=c; n[$1]++; if (c>m[$1]) m[$1]=c; mem[$1]=$3} END {for (k in s) printf "%-40s %6.0f %6.0f %s\n", k, s[k]/n[k], m[k], mem[k]}' "$LOAD_OUT/cpu.log" | sort -k2 -nr
  echo "searches answered without meaning: $("${compose[@]}" logs --since "$since" search 2>&1 | grep -c 'semantic search skipped')"
  return $code
}

case ${1:-} in
up) up ;;
seed) seed ;;
index) index ;;
events) events ;;
sizes) sizes ;;
k6) k6 ;;
down) "${compose[@]}" down -v ;;
*) sed -n 2,4p "$0"; exit 2 ;;
esac
