#!/usr/bin/env bash
# Install k3s and the shared cluster components. Safe to run again.
# Needs curl and Helm 4.3; run as root on the server. If KUBECONFIG already
# reaches a cluster, k3s itself is left alone.
set -euo pipefail

K3S_VERSION=v1.37.4+k3s1
ENVOY_GATEWAY_VERSION=v1.10.1
CNPG_VERSION=1.31.0
NATS_CHART_VERSION=2.15.4
CERT_MANAGER_VERSION=v1.22.0
BARMAN_PLUGIN_VERSION=v0.16.0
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

# The backup plugin needs cert-manager; deploy/backup/enable.sh turns backups on.
kubectl apply --server-side -f \
  "https://github.com/cert-manager/cert-manager/releases/download/$CERT_MANAGER_VERSION/cert-manager.yaml"
kubectl -n cert-manager rollout status deployment/cert-manager-webhook --timeout=5m
for i in $(seq 30); do
  kubectl apply --server-side -f \
    "https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/$BARMAN_PLUGIN_VERSION/manifest.yaml" && break
  [ "$i" -lt 30 ] || exit 1
  sleep 2
done
kubectl -n cnpg-system rollout status deployment/barman-cloud --timeout=5m

kubectl create namespace "$NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
# The CA of the certificates between services; the webhook can lag, as above.
for i in $(seq 30); do
  kubectl -n "$NAMESPACE" apply -f grpc-ca.yaml && break
  [ "$i" -lt 30 ] || exit 1
  sleep 2
done
# Passwords of the database roles; kept if they exist. With the label, CloudNativePG
# applies a changed password at once.
# role_secret <secret> <role>
role_secret() {
  kubectl -n "$NAMESPACE" get secret "$1" >/dev/null 2>&1 ||
    printf 'username=%s\npassword=%s\n' "$2" "$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')" |
    kubectl -n "$NAMESPACE" create secret generic "$1" --type=kubernetes.io/basic-auth --from-env-file=/dev/stdin
  kubectl -n "$NAMESPACE" label secret "$1" cnpg.io/reload=true --overwrite >/dev/null
}
role_secret pg-ping-app ping_app # ping's owner comes with the cluster
for db in identity catalog file scan moderation search community notification analytics revenue fleet; do
  role_secret "pg-$db" "$db"
  role_secret "pg-$db-app" "${db}_app"
done
# The CloudNativePG webhook can lag a few seconds behind its Deployment.
for i in $(seq 30); do
  kubectl -n "$NAMESPACE" apply -f postgres.yaml && break
  [ "$i" -lt 30 ] || exit 1
  sleep 2
done

helm upgrade --install nats nats --repo https://nats-io.github.io/k8s/helm/charts/ --version "$NATS_CHART_VERSION" \
  --namespace "$NAMESPACE" -f nats-values.yaml --wait --timeout 5m

# Dashboard and alert rules; restart lgtm after changing them.
kubectl -n "$NAMESPACE" create configmap observability --from-file=../observability --dry-run=client -o yaml |
  kubectl -n "$NAMESPACE" apply -f -
# Public once the Cloudflare origin certificate is in the Secret "origin-tls" (docs/deploy-k3s.md,
# "Production checklist"): a LoadBalancer with a TLS listener instead of ClusterIP.
if kubectl -n "$NAMESPACE" get secret origin-tls >/dev/null 2>&1; then
  refs='{name: origin-tls}'
  # The image domain may be in another zone, which has a certificate of its own.
  ! kubectl -n "$NAMESPACE" get secret origin-tls-images >/dev/null 2>&1 || refs+=', {name: origin-tls-images}'
  sed -e 's/type: ClusterIP$/type: LoadBalancer/' \
    -e "s/^      port: 80\$/&\n    - name: https\n      protocol: HTTPS\n      port: 443\n      tls: {certificateRefs: [$refs]}/" \
    gateway.yaml | kubectl -n "$NAMESPACE" apply -f - -f gateway-public.yaml
else
  kubectl -n "$NAMESPACE" apply -f gateway.yaml
fi
kubectl -n "$NAMESPACE" apply -f observability.yaml -f redis.yaml -f clamav.yaml -f search.yaml \
  -f imgproxy.yaml -f clickhouse.yaml
# The scanner's way out. Its pod starts once the Secret "scan-env" exists.
kubectl -n "$NAMESPACE" create configmap scan-egress --from-file=start.sh=scan-egress.sh --dry-run=client -o yaml |
  kubectl -n "$NAMESPACE" apply -f -
kubectl -n "$NAMESPACE" apply -f scan-egress.yaml
kubectl -n "$NAMESPACE" rollout status deployment/redis --timeout=5m
kubectl -n "$NAMESPACE" wait --for=condition=Ready cluster.postgresql.cnpg.io/pg --timeout=5m
for db in ping identity catalog file scan moderation search community notification analytics revenue fleet; do
  kubectl -n "$NAMESPACE" wait --for=jsonpath='{.status.applied}'=true "database.postgresql.cnpg.io/$db" --timeout=5m
done
kubectl -n "$NAMESPACE" rollout status deployment/lgtm --timeout=5m
kubectl -n "$NAMESPACE" wait --for=condition=Programmed gateway/modkitsu --timeout=5m
