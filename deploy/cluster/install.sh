#!/usr/bin/env bash
# Install k3s and the shared cluster components. Safe to run again.
# Needs curl and Helm 4.3; run as root on the server. If KUBECONFIG already
# reaches a cluster, k3s itself is left alone.
set -euo pipefail

K3S_VERSION=v1.37.4+k3s1
ENVOY_GATEWAY_VERSION=v1.10.1
CNPG_VERSION=1.31.0
NATS_CHART_VERSION=2.15.4
NAMESPACE=modkitsu

cd "$(dirname "$0")"
command -v helm >/dev/null || { echo "helm is required: https://helm.sh/docs/intro/install/" >&2; exit 1; }
export KUBECONFIG=${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}

if ! kubectl get nodes >/dev/null 2>&1; then
  # Envoy Gateway replaces Traefik and ships the Gateway API CRDs it is tested with.
  curl -sfL "https://raw.githubusercontent.com/k3s-io/k3s/${K3S_VERSION/+/%2B}/install.sh" |
    INSTALL_K3S_VERSION=$K3S_VERSION sh -s - server --disable traefik --disable gateway-api-crd
fi
for _ in $(seq 60); do [ -n "$(kubectl get nodes 2>/dev/null)" ] && break; sleep 2; done
kubectl wait --for=condition=Ready node --all --timeout=180s

helm upgrade --install eg oci://docker.io/envoyproxy/gateway-helm --version "$ENVOY_GATEWAY_VERSION" \
  --namespace envoy-gateway-system --create-namespace --wait --timeout 5m

kubectl apply --server-side -f \
  "https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v$CNPG_VERSION/cnpg-$CNPG_VERSION.yaml"
kubectl -n cnpg-system rollout status deployment/cnpg-controller-manager --timeout=5m

kubectl create namespace "$NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
# The CloudNativePG webhook can lag a few seconds behind its Deployment.
for i in $(seq 30); do
  kubectl -n "$NAMESPACE" apply -f postgres.yaml && break
  [ "$i" -lt 30 ] || exit 1
  sleep 2
done

helm upgrade --install nats nats --repo https://nats-io.github.io/k8s/helm/charts/ --version "$NATS_CHART_VERSION" \
  --namespace "$NAMESPACE" -f nats-values.yaml --wait --timeout 5m

kubectl -n "$NAMESPACE" apply -f observability.yaml -f gateway.yaml
kubectl -n "$NAMESPACE" wait --for=condition=Ready cluster.postgresql.cnpg.io/pg --timeout=5m
kubectl -n "$NAMESPACE" rollout status deployment/lgtm --timeout=5m
kubectl -n "$NAMESPACE" wait --for=condition=Programmed gateway/modkitsu --timeout=5m
