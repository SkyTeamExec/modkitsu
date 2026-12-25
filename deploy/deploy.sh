#!/usr/bin/env bash
# Deploy one service and verify it. usage: deploy/deploy.sh <service> <image-tag>
# Exits non-zero, with the previous release serving, if the rollout or smoke test fails.
set -euo pipefail
service=${1:?usage: deploy.sh <service> <image-tag>}
tag=${2:?usage: deploy.sh <service> <image-tag>}
ns=${NAMESPACE:-modkitsu}
dir=$(cd "$(dirname "$0")" && pwd)
export KUBECONFIG=${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}
[ -f "$dir/values/$service.yaml" ] || { echo "no values file for service: $service" >&2; exit 1; }

# A worker serves nothing through Envoy: its readiness probe is the check.
worker=
! grep -q '^worker: true' "$dir/values/$service.yaml" || worker=1

# smoke.sh is ping's; every other service brings smoke-<service>.sh.
check=smoke-$service.sh
[ "$service" != ping ] || check=smoke.sh
[ -n "$worker" ] || [ -f "$dir/$check" ] || { echo "no smoke test: deploy/$check" >&2; exit 1; }

# The revision serving now; the newest history entry may be a failed one.
previous=$(helm history "$service" -n "$ns" 2>/dev/null |
  awk -F'\t' '$3 ~ /^deployed/ {rev=$1} END {print rev+0}') || previous=0

helm upgrade --install "$service" "$dir/chart" -n "$ns" -f "$dir/values/$service.yaml" \
  --set-string image.tag="$tag" --rollback-on-failure --timeout 5m
[ -z "$worker" ] || { echo "deployed $service:$tag"; exit 0; }

# Envoy is private (ClusterIP), so test through a port-forward on a free port.
log=$(mktemp)
pf=
trap '[ -z "$pf" ] || kill "$pf" 2>/dev/null || true; rm -f "$log"' EXIT
smoke() {
  local envoy port
  envoy=$(kubectl -n envoy-gateway-system get svc -o name \
    -l gateway.envoyproxy.io/owning-gateway-name=modkitsu,gateway.envoyproxy.io/owning-gateway-namespace="$ns") || return 1
  [ -n "$envoy" ] || { echo "no Envoy service found" >&2; return 1; }
  kubectl -n envoy-gateway-system port-forward "$envoy" :80 >"$log" 2>&1 &
  pf=$!
  for _ in $(seq 50); do
    port=$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9]*\).*/\1/p' "$log")
    [ -z "$port" ] || break
    sleep 0.2
  done
  [ -n "$port" ] || { echo "port-forward failed: $(cat "$log")" >&2; return 1; }
  bash "$dir/$check" "http://127.0.0.1:$port"
}

if ! smoke; then
  if [ "$previous" -gt 0 ]; then
    echo "smoke test failed: rolling back $service to revision $previous" >&2
    helm rollback "$service" "$previous" -n "$ns" --wait --timeout 5m
  else
    echo "smoke test failed on first install of $service: nothing to roll back to" >&2
  fi
  exit 1
fi
echo "deployed $service:$tag"
