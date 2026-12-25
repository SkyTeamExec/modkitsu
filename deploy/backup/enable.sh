#!/usr/bin/env bash
# Turn on WAL archiving and daily backups of the "pg" cluster. Safe to run again.
#
# First create the bucket, and the Secret "backup-s3" with its keys (ACCESS_KEY_ID and
# ACCESS_SECRET_KEY), then:
#   BACKUP_BUCKET=name BACKUP_ENDPOINT=https://<account>.r2.cloudflarestorage.com deploy/backup/enable.sh
set -euo pipefail
: "${BACKUP_BUCKET:?}" "${BACKUP_ENDPOINT:?}"
ns=${NAMESPACE:-modkitsu}
dir=$(cd "$(dirname "$0")" && pwd)
export KUBECONFIG=${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}

# Archiving to a store without keys would pile up WAL until the disk is full.
kubectl -n "$ns" get secret backup-s3 >/dev/null

sed -e "s|\${BACKUP_BUCKET}|$BACKUP_BUCKET|" -e "s|\${BACKUP_ENDPOINT}|$BACKUP_ENDPOINT|" "$dir/object-store.yaml" |
  kubectl -n "$ns" apply -f -
kubectl -n "$ns" patch cluster.postgresql.cnpg.io/pg --type=merge -p \
  '{"spec":{"plugins":[{"name":"barman-cloud.cloudnative-pg.io","isWALArchiver":true,"parameters":{"barmanObjectName":"backup"}}]}}'
kubectl -n "$ns" wait --for=condition=ContinuousArchiving cluster.postgresql.cnpg.io/pg --timeout=5m
# Last: the first backup starts at once and needs the archiver.
kubectl -n "$ns" apply -f "$dir/schedule.yaml"
echo "backups enabled: s3://$BACKUP_BUCKET/pg"
