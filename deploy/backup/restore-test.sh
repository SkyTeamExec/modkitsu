#!/usr/bin/env bash
# Prove the backups restore: build an empty "pg-restore" cluster from the object
# store, recover it to a point in time, check it, delete it. Run monthly.
# Reads the live databases and writes only the marker table postgres.restore_probe.
set -euo pipefail
ns=${NAMESPACE:-modkitsu}
export KUBECONFIG=${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}
k() { kubectl -n "$ns" "$@"; }
fail() { echo "restore test FAILED: $*" >&2; exit 1; }

primary() { k get pod -l cnpg.io/cluster=pg,cnpg.io/instanceRole=primary -o name; }
# sql <pod> <database> <query>
sql() { k exec "$1" -c postgres -- psql -v ON_ERROR_STOP=1 -qAt -d "$2" -c "$3"; }
# The tables that only ever grow, so a restore must land between two counts.
counts() { sql "$1" identity "SELECT (SELECT count(*) FROM users) || ' ' || (SELECT count(*) FROM audit_log)"; }

[ -z "$(k get cluster.postgresql.cnpg.io pg-restore --ignore-not-found -o name)" ] ||
  fail "cluster pg-restore already exists; inspect and delete it first"
pg=$(primary)
[ -n "$pg" ] || fail "no primary pod"
image=$(k get cluster.postgresql.cnpg.io pg -o jsonpath='{.spec.imageName}')

# Recovery needs a base backup that ended before the target time.
if ! k get backup.postgresql.cnpg.io -o jsonpath='{.items[?(@.status.phase=="completed")].metadata.name}' | grep -q .; then
  name=pg-restore-test-$(date +%s)
  k apply -f - <<YAML
apiVersion: postgresql.cnpg.io/v1
kind: Backup
metadata: {name: $name}
spec:
  cluster: {name: pg}
  method: plugin
  pluginConfiguration: {name: barman-cloud.cloudnative-pg.io}
YAML
  k wait --for=jsonpath='{.status.phase}'=completed "backup.postgresql.cnpg.io/$name" --timeout=10m
fi

run=$(date +%s)-$$
sql "$pg" postgres "CREATE TABLE IF NOT EXISTS restore_probe (run text, mark text)"
read -r users_before audit_before <<<"$(counts "$pg")"
sql "$pg" postgres "INSERT INTO restore_probe VALUES ('$run', 'before')"
sleep 2
target=$(sql "$pg" postgres "SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"')")
read -r users_after audit_after <<<"$(counts "$pg")"
sleep 2
sql "$pg" postgres "INSERT INTO restore_probe VALUES ('$run', 'after')"
# The segment holding both markers must be in the store before recovery starts.
wal=$(sql "$pg" postgres "SELECT pg_walfile_name(pg_current_wal_lsn())")
sql "$pg" postgres "SELECT pg_switch_wal()" >/dev/null
for _ in $(seq 150); do
  [ "$(sql "$pg" postgres "SELECT coalesce(last_archived_wal >= '$wal', false) FROM pg_stat_archiver")" = t ] && break
  sleep 2
done
[ "$(sql "$pg" postgres "SELECT last_archived_wal >= '$wal' FROM pg_stat_archiver")" = t ] || fail "WAL $wal not archived"

trap 'k delete cluster.postgresql.cnpg.io pg-restore --ignore-not-found --wait' EXIT
# No "plugins" section: the restored cluster must never write to the backup store.
k apply -f - <<YAML
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
metadata: {name: pg-restore}
spec:
  instances: 1
  imageName: $image
  storage: {size: 10Gi}
  bootstrap:
    recovery:
      source: origin
      recoveryTarget: {targetTime: "$target"}
  externalClusters:
    - name: origin
      plugin:
        name: barman-cloud.cloudnative-pg.io
        parameters: {barmanObjectName: backup, serverName: pg}
YAML
k wait --for=condition=Ready cluster.postgresql.cnpg.io/pg-restore --timeout=15m || fail "restored cluster not ready"
restored=$(k get pod -l cnpg.io/cluster=pg-restore,cnpg.io/instanceRole=primary -o name)

marks=$(sql "$restored" postgres "SELECT string_agg(mark, ',') FROM restore_probe WHERE run = '$run'")
[ "$marks" = before ] || fail "point in time $target: markers are '$marks', want 'before'"
read -r users audit <<<"$(counts "$restored")"
[ "$users" -ge "$users_before" ] && [ "$users" -le "$users_after" ] ||
  fail "users: restored $users, want $users_before..$users_after"
[ "$audit" -ge "$audit_before" ] && [ "$audit" -le "$audit_after" ] ||
  fail "audit_log: restored $audit, want $audit_before..$audit_after"
echo "restore test ok: target $target, users $users, audit_log $audit, markers '$marks'"
