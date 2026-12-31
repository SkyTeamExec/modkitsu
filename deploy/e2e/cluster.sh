#!/usr/bin/env bash
# Stage 10 on a throwaway k3s: the whole product from an empty cluster, then the drills.
# Never run it against a server with real data: it installs a fake OAuth provider and
# public test keys. In the Docker cloud sandbox:
#   scripts/sbx-k3s.sh
#   export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
#   sudo -E env "PATH=$PATH" deploy/cluster/install.sh
#   deploy/e2e/cluster.sh images standins deploy flows roll rollback restore mtls
# Needs docker, helm, curl, jq, python3, openssl and sudo.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
export KUBECONFIG=${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}
export TAG=${TAG:-sbx}
ns=modkitsu
services="ping identity catalog file scan moderation search community notification analytics revenue fleet realtime web"
s3=s3.$ns.svc.cluster.local
k() { kubectl -n "$ns" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
step() { echo "== $*"; }
cluster_ip() { k get svc "$1" -o jsonpath='{.spec.clusterIP}'; }
# Envoy's address inside the cluster, which the node reaches.
envoy() {
  kubectl -n envoy-gateway-system get svc -l gateway.envoyproxy.io/owning-gateway-name=modkitsu \
    -o jsonpath='{.items[0].spec.clusterIP}'
}

# One image at a time, dropping docker's copy: the disk is small. Pinned, or the
# kubelet deletes images not yet in use once the disk is 85% full.
load() {
  docker save "$1" | sudo k3s ctr images import - >/dev/null
  sudo k3s ctr images label "$1" io.cri-containerd.pinned=pinned >/dev/null
  docker rmi "$1" >/dev/null
}
images() {
  local s image file
  for s in ${SERVICES:-$services fakeoauth}; do
    step "image $s:$TAG"
    image=ghcr.io/skyteamexec/modkitsu/$s:$TAG
    case $s in
      web) docker build -q -t "$image" web ;;
      fakeoauth) docker build -q -t "$image" -f deploy/dev/fakeoauth/Dockerfile . ;;
      *)
        file=Dockerfile
        [ ! -f "services/$s/Dockerfile" ] || file=services/$s/Dockerfile
        docker build -q -t "$image" -f "$file" --build-arg SERVICE="$s" .
        ;;
    esac
    load "$image"
  done
  docker builder prune -af >/dev/null
}

# What stands in for R2 and the OAuth providers: an S3 store with TLS from the
# internal CA, and the fake provider, both reachable by name from this machine too.
standins() {
  step "fake OAuth provider and S3 store"
  k apply -f - <<YAML
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: s3-tls}
spec:
  secretName: s3-tls
  dnsNames: [$s3]
  privateKey: {algorithm: ECDSA, size: 256}
  issuerRef: {name: modkitsu-grpc}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: s3}
spec:
  selector: {matchLabels: {app.kubernetes.io/name: s3}}
  template:
    metadata: {labels: {app.kubernetes.io/name: s3}}
    spec:
      containers:
        - name: rustfs
          image: rustfs/rustfs:1.1.0
          env:
            - {name: RUSTFS_ACCESS_KEY, value: sandbox-only-key}
            - {name: RUSTFS_SECRET_KEY, value: sandbox-only-secret}
            - {name: RUSTFS_TLS_PATH, value: /tls}
          ports: [{containerPort: 9000}]
          readinessProbe: {tcpSocket: {port: 9000}}
          volumeMounts: [{name: tls, mountPath: /tls}]
      volumes:
        - name: tls
          secret:
            secretName: s3-tls
            items: [{key: tls.crt, path: rustfs_cert.pem}, {key: tls.key, path: rustfs_key.pem}]
---
apiVersion: v1
kind: Service
metadata: {name: s3}
spec:
  selector: {app.kubernetes.io/name: s3}
  ports: [{port: 443, targetPort: 9000}]
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: fakeoauth}
spec:
  selector: {matchLabels: {app.kubernetes.io/name: fakeoauth}}
  template:
    metadata: {labels: {app.kubernetes.io/name: fakeoauth}}
    spec:
      containers:
        - name: fakeoauth
          image: ghcr.io/skyteamexec/modkitsu/fakeoauth:$TAG
          env: [{name: HTTP_ADDR, value: ":9096"}]
          ports: [{containerPort: 9096}]
---
apiVersion: v1
kind: Service
metadata: {name: fakeoauth}
spec:
  selector: {app.kubernetes.io/name: fakeoauth}
  ports: [{port: 9096}]
---
# The stand-ins live at private addresses, which the services may not reach.
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: sandbox-standins}
spec:
  podSelector:
    matchExpressions:
      - {key: app.kubernetes.io/name, operator: In, values: [identity, file, scan-egress, imgproxy]}
  policyTypes: [Egress]
  egress:
    - to: [{podSelector: {matchLabels: {app.kubernetes.io/name: s3}}}]
      ports: [{protocol: TCP, port: 9000}]
    - to: [{podSelector: {matchLabels: {app.kubernetes.io/name: fakeoauth}}}]
      ports: [{protocol: TCP, port: 9096}]
YAML
  k rollout status deployment/s3 --timeout=5m
  k rollout status deployment/fakeoauth --timeout=5m
  sudo sed -i '/# modkitsu$/d' /etc/hosts
  printf '%s %s # modkitsu\n' "$(cluster_ip s3)" "$s3" "$(cluster_ip fakeoauth)" fakeoauth | sudo tee -a /etc/hosts >/dev/null
  k get secret grpc-ca -o jsonpath='{.data.ca\.crt}' | base64 -d | sudo tee /usr/local/share/ca-certificates/modkitsu-sandbox.crt >/dev/null
  sudo update-ca-certificates >/dev/null
}

# A throwaway env, kept so that a second run uses the same keys.
throwaway_env() {
  local env=$HOME/modkitsu-sandbox.env
  [ -f "$env" ] || (umask 077; cat >"$env" <<ENV
PUBLIC_URL=http://localhost:8080
PUBLIC_FILES_URL=https://$s3/modkitsu-public
IMAGES_URL=http://img.localhost:8080
GITHUB_CLIENT_ID=fake-client
GITHUB_CLIENT_SECRET=fake-secret
GITHUB_AUTH_URL=http://fakeoauth:9096/authorize
GITHUB_TOKEN_URL=http://fakeoauth:9096/token
GITHUB_USER_URL=http://fakeoauth:9096/github/user
IDENTITY_KEY=$(openssl rand -base64 32)
S3_ENDPOINT=https://$s3
S3_REGION=us-east-1
S3_ACCESS_KEY=sandbox-only-key
S3_SECRET_KEY=sandbox-only-secret
SCAN_S3_ACCESS_KEY=sandbox-only-key
SCAN_S3_SECRET_KEY=sandbox-only-secret
S3_QUARANTINE_BUCKET=modkitsu-quarantine
S3_PUBLIC_BUCKET=modkitsu-public
MEILI_KEY=$(openssl rand -hex 32)
CLICKHOUSE_PASSWORD=$(openssl rand -hex 32)
INGEST_TOKEN=$(openssl rand -hex 32)
IMGPROXY_KEY=$(openssl rand -hex 32)
IMGPROXY_SALT=$(openssl rand -hex 32)
ENV
  )
  cat "$env"
}

deploy() {
  local s
  step "secrets"
  throwaway_env | deploy/cluster/secrets.sh >/dev/null
  # Only here: the stand-in's certificate comes from the internal CA, at a private address.
  k patch secret file-env --type=merge -p '{"stringData":{"SSL_CERT_FILE":"/tls/ca.crt"}}'
  k patch secret scan-env --type=merge -p '{"stringData":{"SSL_CERT_FILE":"/tls/ca.crt"}}'
  k patch secret imgproxy-env --type=merge -p \
    '{"stringData":{"IMGPROXY_IGNORE_SSL_VERIFICATION":"true","IMGPROXY_ALLOW_PRIVATE_SOURCE_ADDRESSES":"true"}}'
  for s in ${SERVICES:-$services}; do
    step "deploy $s"
    deploy/deploy.sh "$s" "$TAG"
    # The scanner calls nobody, so it has no /tls unless asked.
    [ "$s" != scan ] || helm upgrade scan deploy/chart -n "$ns" --reuse-values --set tls=true --wait --timeout 5m >/dev/null
  done
  k exec deploy/file -- /app setup-storage
  for s in clamav clickhouse embedding meilisearch qdrant imgproxy scan-egress scan; do
    k rollout status "deployment/$s" --timeout=10m
  done
}

smoke() {
  local s base
  base=http://$(envoy)
  for s in $services; do
    case $s in
      ping) deploy/smoke.sh "$base" ;;
      scan) k rollout status deployment/scan --timeout=1m >/dev/null && echo "smoke ok: scan (worker, ready)" ;;
      *) bash "deploy/smoke-$s.sh" "$base" ;;
    esac
  done
}

# Sign-in, upload, scan, review by a moderator with 2FA, publication and download.
flows() {
  step "every smoke script, through Envoy"
  smoke
  step "upload to download, and EICAR"
  kubectl -n envoy-gateway-system port-forward --address 127.0.0.1 \
    "$(kubectl -n envoy-gateway-system get svc -o name -l gateway.envoyproxy.io/owning-gateway-name=modkitsu)" \
    8080:80 >/dev/null &
  local pf=$!
  sleep 3
  CLUSTER=1 IDENTITY_URL=http://localhost:8080 CATALOG_URL=http://localhost:8080 FILE_URL=http://localhost:8080 \
    MODERATION_URL=http://localhost:8080 PUBLIC_FILES_URL=https://$s3/modkitsu-public deploy/e2e/scan.sh ||
    { kill "$pf"; fail "scan flow"; }
  step "an icon goes through quarantine, and the web app's signed URL through imgproxy"
  picture || { kill "$pf"; fail "picture flow"; }
  kill "$pf"
}

picture() (
  identity=http://localhost:8080
  IDENTITY_URL=$identity CATALOG_URL=$identity FILE_URL=$identity
  # shellcheck source=deploy/e2e/lib.sh
  . deploy/e2e/lib.sh
  login creator "painter$run"
  id=$(api creator POST "$catalog/v1/projects" \
    "{\"slug\":\"icon-$run\",\"type\":\"mod\",\"title\":\"Icon\",\"summary\":\"Picture\",\"license\":\"MIT\"}" | jq -er .id)
  python3 deploy/e2e/pictures.py icon "icon-$run" "$work/icon.png"
  begin=$(api creator POST "$file/v1/projects/$id/uploads" \
    "{\"filename\":\"icon.png\",\"size_bytes\":$(wc -c <"$work/icon.png"),\"purpose\":\"icon\"}")
  curl -sSf -o /dev/null -X PUT --data-binary "@$work/icon.png" -H 'Content-Type:' "$(jq -er .url <<<"$begin")"
  api creator POST "$file/v1/uploads/$(jq -er .id <<<"$begin")/complete" >/dev/null
  has_icon() { api creator GET "$catalog/v1/projects/$id" | jq -e '.icon != ""' >/dev/null; }
  wait_for "the icon" has_icon
  src=$(curl -sS -b "$work/creator" "$identity/projects/icon-$run" | grep -o 'http://img\.localhost:8080/[^" ]*' | head -1)
  [ -n "$src" ] || fail "the project page has no image"
  got=$(curl -sS -o /dev/null -w '%{http_code} %{content_type}' "$src")
  [[ $got == "200 image/"* ]] || fail "imgproxy answered $got"
  echo "   $got"
)

# load_start <path>: about 20 requests a second through Envoy, spread over the
# services; load_stop fails on any 5xx or unanswered request.
paths="/ /v1/pings/00000000-0000-0000-0000-000000000000 /v1/me /v1/projects?limit=1 /v1/moderation/queue
  /v1/search?q=a&limit=1 /v1/me/follows /v1/me/notifications /v1/me/revenue
  /v1/projects/00000000-0000-0000-0000-000000000000/stats POST:/v1/versions/00000000-0000-0000-0000-000000000000/uploads"
load_start() {
  codes=$(mktemp)
  rm -f "$codes.stop"
  (
    base=http://$(envoy)
    while [ ! -e "$codes.stop" ]; do
      for p in $paths; do
        method=GET
        case $p in POST:*) method=POST p=${p#POST:} ;; esac
        curl -s -m 10 -o /dev/null -X "$method" -w "%{http_code} $p\n" "$base$p" >>"$codes" &
        sleep 0.033
      done
    done
    wait
  ) &
  loader=$!
  load_from=$SECONDS
  sleep 5
}
load_stop() {
  # Until the replaced pods have drained and gone.
  while k get pods -l app.kubernetes.io/component=server --no-headers | grep -q Terminating; do sleep 2; done
  sleep 5
  touch "$codes.stop"
  wait "$loader"
  echo "   $(wc -l <"$codes") requests, $(($(wc -l <"$codes") / (SECONDS - load_from + 5))) a second; by status:$(cut -d' ' -f1 "$codes" | sort | uniq -c | tr '\n' ' ')"
  ! grep -E '^(5|000)' "$codes" | sort | uniq -c | grep . || fail "5xx or unanswered requests"
}

roll() {
  step "rolling restart of every service under load"
  local s start=$SECONDS
  load_start
  for s in $services; do k rollout restart "deployment/$s" >/dev/null; done
  for s in $services; do k rollout status "deployment/$s" --timeout=10m >/dev/null; done
  echo "   restarted in $((SECONDS - start)) s"
  load_stop
}

# A release that migrates and then never becomes ready.
rollback() {
  step "a bad release of catalog under load"
  local before image=ghcr.io/skyteamexec/modkitsu/catalog
  before=$(k get deployment catalog -o jsonpath='{.spec.template.spec.containers[0].image}')
  { docker build -q -t "$image:bad" --build-arg SERVICE=catalog . &&
    printf 'FROM %s:bad\nENV HTTP_ADDR=:9999\n' "$image" | docker build -q -t "$image:bad" -; } >/dev/null
  load "$image:bad"
  load_start
  ! deploy/deploy.sh catalog bad || fail "the bad release was accepted"
  load_stop
  [ "$(k get deployment catalog -o jsonpath='{.spec.template.spec.containers[0].image}')" = "$before" ] ||
    fail "catalog does not run $before"
  helm history catalog -n "$ns" --max 3
}

restore() {
  step "back up to a test store, then restore to a point in time"
  k apply -f deploy/backup/test-store.yaml >/dev/null
  k rollout status deployment/test-store --timeout=5m
  k wait --for=condition=Complete job/test-store-bucket --timeout=5m
  BACKUP_BUCKET=modkitsu-test BACKUP_ENDPOINT=http://test-store:9000 deploy/backup/enable.sh
  local start=$SECONDS
  deploy/backup/restore-test.sh
  echo "   restore drill took $((SECONDS - start)) s (target: under 4 h)"
  echo "   archive_timeout: $(k exec pg-1 -c postgres -- psql -qtAXc 'SHOW archive_timeout') (target: lose under 15 min)"
}

# grpc <pod> <certificate secret or -> <CA secret> <address> <method>: one call from a pod.
grpc() {
  local pod=$1 secret=$2 address=$4 method=$5 proto
  proto=${method%%.*}
  local args="\"-cacert\",\"/ca/ca.crt\""
  local mounts='{"name":"ca","mountPath":"/ca"},{"name":"proto","mountPath":"/proto"}'
  local volumes="{\"name\":\"ca\",\"secret\":{\"secretName\":\"$3\",\"items\":[{\"key\":\"ca.crt\",\"path\":\"ca.crt\"}]}},{\"name\":\"proto\",\"configMap\":{\"name\":\"mtls-proto\"}}"
  if [ "$secret" != - ]; then
    args="$args,\"-cert\",\"/tls/tls.crt\",\"-key\",\"/tls/tls.key\""
    mounts="$mounts,{\"name\":\"tls\",\"mountPath\":\"/tls\"}"
    volumes="$volumes,{\"name\":\"tls\",\"secret\":{\"secretName\":\"$secret\"}}"
  fi
  k delete pod "$pod" --ignore-not-found >/dev/null
  k run "$pod" --restart=Never --image=fullstorydev/grpcurl:v1.9.3 --labels=app.kubernetes.io/component=server \
    --overrides="{\"spec\":{\"containers\":[{\"name\":\"$pod\",\"image\":\"fullstorydev/grpcurl:v1.9.3\",\"args\":[$args,\"-max-time\",\"10\",\"-import-path\",\"/proto\",\"-proto\",\"$proto.proto\",\"-d\",\"{}\",\"$address\",\"$method\"],\"volumeMounts\":[$mounts]}],\"volumes\":[$volumes]}}" >/dev/null
  for _ in $(seq 60); do
    case $(k get pod "$pod" -o jsonpath='{.status.phase}') in Succeeded | Failed) break ;; esac
    sleep 2
  done
  k logs "$pod" | tr '\n' ' '
  k delete pod "$pod" >/dev/null
}

mtls() {
  step "who may call identity over gRPC"
  k create configmap mtls-proto --from-file=identity.proto=api/proto/identity/v1/identity.proto \
    --dry-run=client -o yaml | k apply -f - >/dev/null
  # A certificate of our CA for a name no service trusts, and one of another CA.
  k apply -f - >/dev/null <<YAML
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: intruder}
spec: {secretName: intruder-tls, dnsNames: [intruder], usages: [client auth], issuerRef: {name: modkitsu-grpc}}
---
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: stranger}
spec: {secretName: stranger-tls, dnsNames: [catalog], usages: [client auth], issuerRef: {name: selfsigned}}
YAML
  k wait --for=condition=Ready certificate/intruder certificate/stranger --timeout=2m >/dev/null
  local method=identity.v1.IdentityService/Introspect out name secret
  for name in none:- stranger:stranger-tls intruder:intruder-tls catalog:catalog-tls; do
    secret=${name#*:} name=${name%%:*}
    out=$(grpc "mtls-$name" "$secret" grpc-ca identity:9090 "$method")
    echo "   $name: $out"
    # The service's own answer to an empty request proves the handshake passed.
    if [ "$name" = catalog ]; then
      grep -qE 'Code: (InvalidArgument|Unauthenticated)' <<<"$out" || fail "catalog's certificate is refused"
    else
      grep -qE 'Code: (InvalidArgument|Unauthenticated)|"userId"' <<<"$out" && fail "$name got through"
    fi
  done
  k delete certificate intruder stranger >/dev/null
  k delete secret intruder-tls stranger-tls >/dev/null
}

[ $# -gt 0 ] || fail "usage: cluster.sh images|standins|deploy|flows|roll|rollback|restore|mtls..."
for cmd; do "$cmd"; done
