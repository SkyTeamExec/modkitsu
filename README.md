# ModKitsu

Open source platform for Minecraft: Java Edition content. License: AGPL-3.0.

Design: [docs/design.md](docs/design.md). Progress: [docs/PROGRESS.md](docs/PROGRESS.md).

## Run locally

Needs Go 1.27 and Docker.

    docker compose -f deploy/compose.yaml up -d --wait
    export DATABASE_URL='postgres://modkitsu:modkitsu@127.0.0.1:5432/ping?sslmode=disable'
    export NATS_URL='nats://127.0.0.1:4222'
    export OTEL_EXPORTER_OTLP_ENDPOINT='http://127.0.0.1:4318'  # optional
    go run ./services/ping migrate
    go run ./services/ping serve

    curl -d '{"message":"hi"}' -H 'Idempotency-Key: demo' http://127.0.0.1:8080/v1/pings

Traces are in Grafana at <http://127.0.0.1:3000> (Explore, Tempo).

## Test

Tests start their own containers, so only Docker has to be running:

    go test -race ./...

Without local Docker, `scripts/sbx.sh 'go test -race ./...'` runs them in a Docker cloud sandbox.

## New service

Copy `services/ping`, then change the name, routes, events and migrations.

## Deploy (k3s)

On the server, with [Helm](https://helm.sh/docs/intro/install/) 4.3 installed, as root:

    deploy/cluster/install.sh

It installs k3s, Envoy Gateway, CloudNativePG, NATS and Grafana, and is safe to run again.

### Secrets

Each service reads the Secret `<service>-env`. Store `DATABASE_URL` and `NATS_URL`
(`nats://nats:4222`) in Infisical under `/ping`; the database URL is the one
CloudNativePG generated:

    kubectl -n modkitsu get secret pg-app -o jsonpath='{.data.uri}' | base64 -d

Then copy them into the cluster without writing them to disk:

    infisical export --env=dev --path=/ping --format=dotenv \
      | kubectl -n modkitsu create secret generic ping-env --from-env-file=/dev/stdin \
          --dry-run=client -o yaml | kubectl apply -f -

### Release a service

    helm upgrade --install ping deploy/chart -n modkitsu -f deploy/values/ping.yaml \
      --set image.tag=<sha> --rollback-on-failure --timeout 5m
    kubectl -n envoy-gateway-system port-forward \
      "$(kubectl -n envoy-gateway-system get svc -l gateway.envoyproxy.io/owning-gateway-name=modkitsu -o name)" 8080:80 &
    deploy/smoke.sh http://127.0.0.1:8080

### Public access

The gateway is a ClusterIP service, so nothing is public yet. Until the domain and
the Cloudflare origin certificate are installed, the server firewall (set it at the
provider) must allow only SSH. Never expose the k3s API port 6443 to the internet.
To go public, add the TLS listener and change `envoyService.type` in
`deploy/cluster/gateway.yaml` to `LoadBalancer`; k3s publishes such a service past
host firewalls like ufw.

### Without a server

In the Docker cloud sandbox, `scripts/sbx-k3s.sh` starts a throwaway k3s; then run
`KUBECONFIG=/etc/rancher/k3s/k3s.yaml deploy/cluster/install.sh`. The sandbox kernel
cannot enforce NetworkPolicy.
