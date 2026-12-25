# ModKitsu

Open source platform for Minecraft: Java Edition content. License: AGPL-3.0. Third-party licenses: [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

Design: [docs/design.md](docs/design.md). Progress: [docs/PROGRESS.md](docs/PROGRESS.md).

## Run locally

Needs Docker. One command builds and starts the whole product (about 6 GB of RAM; on a small
machine set `COMPOSE_PARALLEL_LIMIT=1`):

    docker compose -f deploy/compose.yaml up -d --wait --build

The site is on <http://localhost:8080>: Envoy sends `/v1` to the services and everything else
to the web app. Files come from port 9000 and resized images from port 8086, which stand in
for the separate domains of production. "Continue with GitHub" goes to a fake provider that
signs anyone in as anyone.

`ping`, the service others are copied from, runs outside compose and needs Go 1.27:

    export DATABASE_URL='postgres://modkitsu:modkitsu@127.0.0.1:5432/ping?sslmode=disable'
    export NATS_URL='nats://127.0.0.1:4222'
    export OTEL_EXPORTER_OTLP_ENDPOINT='http://127.0.0.1:4318'  # optional
    go run ./services/ping migrate
    HTTP_ADDR=127.0.0.1:8090 go run ./services/ping serve

    curl -d '{"message":"hi"}' -H 'Idempotency-Key: demo' http://127.0.0.1:8090/v1/pings

Traces are in Grafana at <http://127.0.0.1:3000> (Explore, Tempo).

## Sign in locally (identity)

Open <http://localhost:8080/signin> (Chrome or Firefox; use `localhost`, not `127.0.0.1`),
continue with either provider and type any name. The credentials and keys in
`deploy/compose.yaml` are public development values.

Admin commands:

    docker compose -f deploy/compose.yaml exec identity /app grant-admin <username>
    docker compose -f deploy/compose.yaml exec identity /app reset-mfa <username>

`reset-mfa` is for a lost authenticator (there are no recovery codes): it removes
two-factor, signs the user out and is audited. Check who is asking before you run it.
In the cluster: `kubectl -n modkitsu exec deploy/identity -- /app reset-mfa <username>`.

A scanner false positive blocks a file everywhere. After checking it, lift the block,
fix the rule, then queue a rescan:

    docker compose -f deploy/compose.yaml exec scan /app unblock <sha512> "<reason>"
    docker compose -f deploy/compose.yaml exec scan /app rescan

The unblock is audited. A version rejected for that file stays rejected until its team
appeals.

## Upload a file (catalog and file)

Compose also runs catalog on <http://localhost:8082>, file on <http://localhost:8083> and
RustFS as object storage on <http://localhost:9000>. After signing in as above, send the
session cookie with `X-CSRF-Token` (from `/v1/me`): create a project (`POST /v1/projects`)
and a version (`POST /v1/projects/{id}/versions`), ask for an upload
(`POST :8083/v1/versions/{id}/uploads`), `PUT` the file to the returned URL, then
`POST :8083/v1/uploads/{id}/complete`. The file stays in quarantine: nothing downloads until
it is scanned and published. All routes are in [api/openapi.yaml](api/openapi.yaml).

## Scan and publish (scan and moderation)

Compose also runs the scanner, ClamAV (about 2 GB of RAM) and moderation on
<http://localhost:8084>. Submitting a version (`POST :8082/v1/versions/{id}/submit`)
sends it through the pipeline: malicious files are rejected, suspicious ones and the first
three versions of a new creator wait in `GET /v1/moderation/queue`, the rest publish.
The whole flow, with EICAR and a clean file, is a script (needs curl, jq and python3):

    docker compose -f deploy/compose.yaml up -d --wait --build
    deploy/e2e/scan.sh

After changing `services/scan/rules` or a ClamAV signature that matters, queue every file
again (this also retries files whose scans kept failing):

    docker compose -f deploy/compose.yaml exec scan /app rescan

In the cluster: `kubectl -n modkitsu exec deploy/scan -- /app rescan`.

## Search

Compose also runs search on <http://localhost:8085> with Meilisearch, Qdrant and a CPU
embedding server for `multilingual-e5-small` (about 1 GB of disk for image and model, which
is downloaded on first start). Public projects appear a moment after they change:

    curl 'http://localhost:8085/v1/search?q=make+caves+scarier&loader=fabric'
    curl 'http://localhost:8085/v1/projects/<id>/similar'

`deploy/e2e/search.sh` publishes three mods, finds them by typo and by meaning, then stops
Qdrant and checks that keyword search still answers quickly.

The indexes hold no source data. After losing one, changing index settings or the model,
rebuild both from catalog while search keeps answering:

    docker compose -f deploy/compose.yaml exec search /app reindex

In the cluster: `kubectl -n modkitsu exec deploy/search -- /app reindex`.

## Follow, comments and notifications

Compose also runs community on <http://localhost:8087> and notification on
<http://localhost:8088>. Followers are told about new versions in the inbox at
<http://localhost:8080/notifications>.

Email goes through a self-hosted [Novu](https://novu.co), which is optional. ModKitsu does
not collect email addresses yet, so nothing is mailed; the hand-over to Novu works. To run it
(about 6 GB of images):

    docker compose -f deploy/compose.yaml --profile novu up -d --wait
    # Register a local account and read the API key of its environment:
    deploy/dev/novu-key.sh            # prints NOVU_API_KEY
    NOVU_URL=http://novu-api:3000 NOVU_API_KEY=<key> docker compose -f deploy/compose.yaml up -d notification
    docker compose -f deploy/compose.yaml exec notification /app setup-novu email

In the cluster, apply `deploy/cluster/novu.yaml` (its Secrets are described at its top), put
`NOVU_URL=http://novu-api:3000` and `NOVU_API_KEY` in the Secret `notification-env`, then
`kubectl -n modkitsu exec deploy/notification -- /app setup-novu email`.

`setup-novu` only creates the workflows that are missing and leaves existing ones as they are.
To take a changed template, delete the `modkitsu-*` workflows in the Novu dashboard and run it
again, or edit the email body there. Workflows made by an earlier version need
`{{payload.message | escape}}` in the email body: project titles are typed by creators.

## Statistics and revenue

Compose runs analytics on <http://localhost:8089>, revenue on <http://localhost:8090> and
ClickHouse. A day (UTC) is counted six hours after it ends and its numbers are then final.
To close days by hand, for good:

    docker compose -f deploy/compose.yaml exec analytics /app close 2027-07-01 2027-07-31

An administrator with two-factor sets the creators' share and settles finished months at
<http://localhost:8080/admin/revenue>. No ad network is connected and payouts are switched
off. `deploy/e2e/revenue.sh` runs the whole way from a download to a reversal.

## Web

`web/` is SvelteKit on Bun, rendered on the server. It calls the services directly and passes
the visitor's address on, so rate limits count visitors, not the web app. To work on it with
the compose stack running:

    cd web && bun install && cp .env.example .env
    bun run dev        # http://localhost:5173; sign in on port 8080, the cookie is shared
    bun run check && bun run lint && bun run test
    bun run api        # after changing api/openapi.yaml: regenerates the client's types

`deploy/e2e/web.sh` publishes test projects through the API, then runs the Playwright tests of
`web/e2e` in a container: search to download; upload to review and publication; malware,
reports and appeals; reading without JavaScript; sign-in with two-factor; keyboard, reduced
motion and axe on every page. Screenshots land in `web/test-results/shots`.

## Test

Tests start their own containers, so only Docker has to be running, plus the `yara` program
for the scanner tests (`apt-get install yara`):

    go test -race ./...

Without local Docker, `scripts/sbx.sh 'go test -race ./...'` runs them in a Docker cloud sandbox.

## New service

Copy `services/ping`, then change the name, routes, events and migrations.

## Deploy (k3s)

On the server, with [Helm](https://helm.sh/docs/intro/install/) 4.3 installed, as root:

    deploy/cluster/install.sh

It installs k3s, Envoy Gateway, CloudNativePG, NATS and Grafana, and is safe to run again.

### Secrets

Each service reads the Secret `<service>-env`, and its migration Job also
`<service>-migrate-env`. Every database has two roles: the owner, which only migrates,
and `<service>_app`, which serves and cannot change the schema or rewrite audit logs and
the ledger. So `DATABASE_URL` is the runtime role in `<service>-env` (password in the
Secret `pg-<service>-app`) and the owner in `<service>-migrate-env` (`pg-<service>`; for
ping, `pg-app`). A service refuses to start with the owner's URL. Store `DATABASE_URL`
and `NATS_URL` (`nats://nats:4222`) in Infisical under `/ping` and copy them into the
cluster without writing them to disk:

    infisical export --env=dev --path=/ping --format=dotenv \
      | kubectl -n modkitsu create secret generic ping-env --from-env-file=/dev/stdin \
          --dry-run=client -o yaml | kubectl apply -f -
    kubectl -n modkitsu create secret generic ping-migrate-env \
      --from-literal=DATABASE_URL="$(kubectl -n modkitsu get secret pg-app -o jsonpath='{.data.uri}' | base64 -d)"

For identity, fill the Secret `identity-env` with the variables in
[deploy/.env.example](deploy/.env.example). Its database is `identity` on `pg-rw:5432`,
user `identity_app` (owner's URL: user `identity`, in `identity-migrate-env`). Keep a copy of `IDENTITY_KEY`
in Infisical: the database backup is useless for two-factor without it.

For catalog and file, fill `catalog-env` and `file-env` the same way (databases `catalog`
and `file`, passwords in `pg-catalog-app` and `pg-file-app`), and `scan-env` and `moderation-env`
(databases `scan` and `moderation`), and `search-env` (database `search`, plus `MEILI_KEY`,
which Meilisearch waits for). For analytics and revenue (databases `analytics` and `revenue`),
`analytics-env` also needs `CLICKHOUSE_PASSWORD`, which ClickHouse reads too, and
`INGEST_TOKEN` (24 characters or more, the same in `web-env`). `install.sh` also runs ClamAV, Meilisearch, Qdrant and the
embedding server. For the web app, fill `web-env` and `imgproxy-env`; imgproxy needs a domain of
its own (see `deploy/cluster/imgproxy.yaml`). The scan worker may only
reach the database, NATS, ClamAV and object storage: its values file lists Cloudflare's
ranges, so change `egressCIDRs` for another store.

In R2, create both buckets, give only the public one a custom domain, and add a lifecycle
rule on the quarantine bucket that deletes `uploads/` and `staging/` after one day. Browsers
upload to it directly, so also give the quarantine bucket this CORS policy, with your site:

    [{"AllowedOrigins": ["https://example.com"], "AllowedMethods": ["PUT"],
      "AllowedHeaders": ["content-type"], "MaxAgeSeconds": 3600}]

### Backups

Daily base backup plus continuous WAL archiving (at most 5 minutes behind) to any
S3-compatible store outside the server, kept 30 days. Create the bucket, then:

    kubectl -n modkitsu create secret generic backup-s3 --from-env-file=/dev/stdin  # ACCESS_KEY_ID=…, ACCESS_SECRET_KEY=…
    BACKUP_BUCKET=<bucket> BACKUP_ENDPOINT=https://<account>.r2.cloudflarestorage.com deploy/backup/enable.sh

Every month run `deploy/backup/restore-test.sh`. It restores into a temporary empty
cluster `pg-restore` at a point in time, checks markers and row counts, and deletes it;
the server needs free disk for a second copy of the database. To try it without R2,
apply `deploy/backup/test-store.yaml` and use bucket `modkitsu-test` with endpoint
`http://test-store:9000`.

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

## License

- Everything is [AGPL-3.0](LICENSE), except as below.
- [api/](api/) (the OpenAPI description, the protobuf definitions and the Go code
  generated from them) is [MIT](api/LICENSE), so clients of any license can be built on it.
- Not licensed at all: the name "ModKitsu", the logo and the mascot. A fork needs its own.
- Dependencies keep their own licenses: [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

Operating it: [docs/runbooks/](docs/runbooks/).
