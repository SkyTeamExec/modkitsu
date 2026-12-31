# Development

How to run ModKitsu on your own machine, try each part of it and test a change. To contribute, read
[CONTRIBUTING.md](../CONTRIBUTING.md) first; for how the parts fit together,
[architecture.md](architecture.md).

Only the website? Go straight to [Web](#web): it runs alone, with sample data.

## Run everything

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
it is scanned and published. All routes are in [api/openapi.yaml](../api/openapi.yaml).

## Scan and publish (scan and moderation)

Compose also runs the scanner, ClamAV (about 2 GB of RAM) and moderation on
<http://localhost:8084>. Submitting a version (`POST :8082/v1/versions/{id}/submit`)
sends it through the pipeline: malicious files are rejected, a new project waits in
`GET /v1/moderation/queue` with its newest version, and once it is approved only versions with
something suspicious wait there; the rest publish.

The whole flow, with EICAR and a clean file, is a script (needs curl, jq and python3):

    docker compose -f deploy/compose.yaml up -d --wait --build
    deploy/e2e/scan.sh

After changing `services/scan/rules` or a ClamAV signature that matters, queue every file
again (this also retries files whose scans kept failing):

    docker compose -f deploy/compose.yaml exec scan /app rescan

In the cluster: `kubectl -n modkitsu exec deploy/scan -- /app rescan`.

## Open pages (realtime)

Pages and the launcher hear of changes over a WebSocket at `/v1/live` (realtime), and then read their data
again; figures of servers and nodes come along with the news. `<html data-live>` says that it is open.
A service tells of a change with `event.Changed` or `event.Tell` (`platform/event/live.go`).
`TestLoad` in `services/realtime` opens thousands of connections at once.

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

Email goes through a self-hosted [Novu](https://novu.co), which is optional. The address is the one a sign-in provider confirms; notification asks
identity for it when it sends. With `NOVU_PASSWORD` and `SMTP_*` instead of a key, as in
`deploy/docker`, notification sets Novu up itself ([sign-in.md](sign-in.md#email)). By hand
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

## Game servers (fleet)

With the sample data, `/servers`, `/nodes` and `/server-list` show servers that pretend to run. A real one needs a node:
`deploy/e2e/fleet.sh` starts one in a container beside the compose stack, makes a server on it and joins. The tests of
`services/fleet` run the agent itself in a container when `MODKITSU_NODE_E2E` names an image, such as `debian:13`.

## Statistics and revenue

Compose runs analytics on <http://localhost:8089>, revenue on <http://localhost:8090> and
ClickHouse. A day (UTC) is counted six hours after it ends and its numbers are then final.
To close days by hand, for good:

    docker compose -f deploy/compose.yaml exec analytics /app close 2027-07-01 2027-07-31

An administrator with two-factor sets the creators' share and settles finished months at
<http://localhost:8080/admin/revenue>. No ad network is connected.
`deploy/e2e/revenue.sh` runs the whole way from a download to a reversal.

A settled month can be withdrawn 60 days after it ended. Every payment method is switched off
until an administrator turns it on at <http://localhost:8080/admin/payouts>. No payment provider
is connected either: an administrator sends the money outside ModKitsu and records the reference
there, or refuses, which puts the amount back. The address is deleted with the decision.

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

Copy `services/ping`, then change the name, routes, events and migrations. It also needs its values in
`deploy/values`, a check in `deploy/smoke`, and a place in the compose files and in Envoy's routes.
