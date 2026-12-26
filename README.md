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

In the cluster, apply `deploy/cluster/novu.yaml` (its Secrets are described at its top), add
`NOVU_URL=http://novu-api:3000` and `NOVU_API_KEY` to the values of `deploy/cluster/secrets.sh`
and run it, restart notification, then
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
the visitor's address on, so rate limits count visitors, not the web app. To work on it, nothing
else has to run:

    cd web && bun install
    bun run dev        # http://localhost:5173, with sample data

"Sign in", then "Continue with GitHub", offers sample accounts: a creator, a new player, a
moderator and an administrator. Uploads, reviews, comments and every other change work and stay
until a hard refresh (Ctrl+F5, or any refresh with the cache disabled in the developer tools) or a
restart. The data is in `web/dev/data.ts`; `web/dev/mock.ts` answers like the services, but does not
check everything they do.

To use the compose stack instead, `cp .env.example .env`; sign in on port 8080, the cookie is
shared. Remove `.env` to go back to the sample data.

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

## Deploy

Two ways, with the same images:

- **Docker Compose or Dokploy**: one server, a stack per engine and one for ModKitsu, plain HTTP
  on port 80 behind your proxy. Steps: [deploy/docker/README.md](deploy/docker/README.md).
- **k3s**, below: rolling updates, continuous database backups and alert rules.

## Deploy (k3s)

On the server, as root, from a checkout of this repository, with `curl`, `openssl` and
[Helm](https://helm.sh/docs/intro/install/) 4.3 installed:

    deploy/cluster/install.sh

It installs k3s, Envoy Gateway, CloudNativePG, cert-manager, NATS, Redis, ClamAV, the
search engines, ClickHouse, imgproxy and Grafana, and is safe to run again. Some pods
show `CreateContainerConfigError` until the next step creates their Secrets.

### Secrets

Keep the values of [deploy/.env.example](deploy/.env.example) in Infisical and pipe them
into the script, which builds every `<service>-env` Secret without writing to disk:

    infisical export --env=prod --format=dotenv | deploy/cluster/secrets.sh

Every database has two roles: the owner, which only migrates (`<service>-migrate-env`),
and `<service>_app`, which serves and cannot change the schema or rewrite audit logs and
the ledger (`<service>-env`). The script reads both passwords from the Secrets
`install.sh` made; a service refuses to start with the owner's URL. Keep a copy of
`IDENTITY_KEY` in Infisical: the database backup is useless for two-factor without it.

After changing a value, run the script again and restart who reads it
([rotation](docs/runbooks/secrets-rotation.md)).

The scan worker may only reach the database, NATS, ClamAV and, through a proxy, the
host of `S3_ENDPOINT`.

### First deploy

In this order, with the image tag CI pushed (the commit SHA):

    for s in identity catalog file scan moderation search community notification analytics revenue web; do
      deploy/deploy.sh "$s" <sha> || break
    done

Then register, enrol two-factor on the site, and make yourself the first administrator:

    kubectl -n modkitsu exec deploy/identity -- /app grant-admin <username>

`ping`, the template service, has a public write route; deploy it only to try the pipeline.

## Production checklist

Nothing below has been run against a real server, Cloudflare or R2.

1. **VPS**: 8–12 vCPU, 32 GB RAM, 300 GB NVMe, a systemd Linux. In the provider's
   firewall allow 22 from you and 443 from [Cloudflare's ranges](https://www.cloudflare.com/ips/)
   only. k3s publishes services past host firewalls, so this must be the provider's.
   Never expose 6443.
2. **GHCR pull secret** (private packages): a GitHub token with only `read:packages`, in
   `/etc/rancher/k3s/registries.yaml` (mode 600), then `systemctl restart k3s`:

       configs:
         ghcr.io:
           auth: {username: <github-user>, password: <token>}

3. **R2**: buckets `modkitsu-quarantine`, `modkitsu-public` and one for backups. Give only
   the public one a custom domain (`PUBLIC_FILES_URL`). On the quarantine bucket add a
   lifecycle rule deleting `uploads/` and `staging/` after one day, and this CORS policy
   with your site:

       [{"AllowedOrigins": ["https://example.com"], "AllowedMethods": ["PUT"],
         "AllowedHeaders": ["content-type"], "MaxAgeSeconds": 3600}]

   API tokens: read and write on the two content buckets (`S3_ACCESS_KEY`), read only on
   quarantine (`SCAN_S3_ACCESS_KEY`), read and write on the backup bucket.
4. **Sign-in**: any of these, each with the redirect URL `<PUBLIC_URL>/v1/auth/<provider>/callback`.
   The sign-in page offers those that are set. The values go to Infisical.

   | Provider | Where | Variables |
   | --- | --- | --- |
   | `github` | Settings, Developer settings, OAuth Apps | `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` |
   | `discord` | Developer portal, OAuth2 | `DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET` |
   | `google` | Google Cloud console, Credentials, OAuth client ID (web) | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` |
   | `gitlab` | User settings, Applications, scope `read_user` | `GITLAB_CLIENT_ID`, `GITLAB_CLIENT_SECRET` |
   | `microsoft` | Entra admin center, App registrations | `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET` |
   | `steam` | steamcommunity.com/dev/apikey; no redirect URL to register | `STEAM_API_KEY` |
5. **Infisical**: a project with environment `prod` holding every variable of
   [deploy/.env.example](deploy/.env.example); install the CLI on the server and
   `infisical login` with a read-only machine identity.
6. Run `install.sh`, `secrets.sh`, the backups below and the first deploy above.
7. **DNS and TLS** (Cloudflare): proxied `A` records for the site and the image domain to
   the server; SSL mode "Full (strict)". Create an origin certificate (SSL/TLS, Origin
   Server) covering them, then on the server:

       kubectl -n modkitsu create secret tls origin-tls --cert=origin.pem --key=origin.key
       # only if the image domain is in another zone, with that zone's certificate:
       kubectl -n modkitsu create secret tls origin-tls-images --cert=img.pem --key=img.key
       deploy/cluster/install.sh

   Envoy now listens publicly with TLS, and takes the visitor's address from
   `CF-Connecting-IP` (`deploy/cluster/gateway-public.yaml`). Do not cache `/v1/*` or
   signed-in pages in Cloudflare.
8. **GitHub**: repository secrets `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`, `VPS_KNOWN_HOSTS`
   for the deploy workflow; the SSH user needs helm, kubectl and the kubeconfig.
9. Check: `deploy/smoke-web.sh https://<site>`, sign in with each provider, upload a file,
   then `deploy/backup/restore-test.sh`.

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

### Without a server

In the Docker cloud sandbox, `scripts/sbx-k3s.sh` starts a throwaway k3s; the header of
`deploy/e2e/cluster.sh` shows how to install everything on it and run the drills (upload
to download, rolling restart, bad release, restore, mTLS). The sandbox kernel cannot
enforce NetworkPolicy.

## License

Copyright (C) 2026 ModKitsu contributors.

- Everything is [AGPL-3.0](LICENSE), except as below.
- [api/](api/) (the OpenAPI description, the protobuf definitions and the Go code
  generated from them) is [MIT](api/LICENSE), so clients of any license can be built on it.
- Not licensed at all: the name "ModKitsu", the logo and the mascot. A fork needs its own.
- Dependencies keep their own licenses: [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

Operating it: [docs/runbooks/](docs/runbooks/).
