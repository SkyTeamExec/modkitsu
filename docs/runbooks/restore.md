# Restore the database

Alerts: `BackupFailed`, `BackupTooOld`, `BackupMetricsMissing`, `WALArchivingFails`.

    kubectl -n modkitsu get backups.postgresql.cnpg.io
    kubectl -n modkitsu get cluster.postgresql.cnpg.io pg -o jsonpath='{.status.conditions}'
    kubectl -n modkitsu logs pg-1 -c plugin-barman-cloud --since=1h

Monthly drill (restores into a throwaway cluster and deletes it):

    deploy/backup/restore-test.sh

## Real restore

Not yet rehearsed as written here. It keeps the damaged cluster until you are sure.

1. Stop writers: `kubectl -n modkitsu scale deployment -l app.kubernetes.io/component=server --replicas=0`
2. Apply the `pg-restore` Cluster from `deploy/backup/restore-test.sh`, with `targetTime`
   set to just before the damage (UTC, `2027-01-31T12:34:56Z`), or without
   `recoveryTarget` for everything archived.
3. `kubectl -n modkitsu wait --for=condition=Ready cluster.postgresql.cnpg.io/pg-restore --timeout=30m`
4. In every `<service>-env` and `<service>-migrate-env`, change the host `pg-rw` to
   `pg-restore-rw` (and in Infisical). Passwords are restored with the data.
5. Scale the services up again, then `deploy/smoke-<service>.sh <url>`.
6. `pg-restore` has no backups of its own yet: enable them under another `serverName`
   before relying on it, and add it to `deploy/cluster/postgres.yaml`.
7. Search is derived data: `kubectl -n modkitsu exec deploy/search -- /app reindex`
