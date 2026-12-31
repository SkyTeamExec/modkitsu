# Install with Docker Compose or Dokploy

One server, no Kubernetes. Every engine is a stack of its own; ModKitsu itself (all services,
the web app and Envoy) is one stack, `app.yaml`. Envoy answers plain HTTP on port 80. TLS is
the job of the proxy in front.

| File | What | Needed |
| --- | --- | --- |
| `postgres.yaml` | the data | yes |
| `redis.yaml`, `nats.yaml` | rate limits, events | yes |
| `clickhouse.yaml` | statistics | yes |
| `meilisearch.yaml`, `qdrant.yaml`, `embedding.yaml` | search | yes |
| `clamav.yaml` | virus scanner | yes |
| `imgproxy.yaml` | resized images | yes |
| `storage.yaml` | uploaded files on this server (RustFS) | unless you use Cloudflare R2 |
| `novu.yaml` | notifications by email (900 MB of RAM) | no |
| `observability.yaml` | Grafana, traces, metrics | no |
| `app.yaml` | ModKitsu | yes, last |

**Server**: Linux with Docker and Compose 2.30 or newer. At rest everything uses about 4 GB of
RAM; have 8 GB at the least and 16 GB to be comfortable. ClamAV briefly doubles its 1 GB when
it reloads signatures. Ports 80 and 443 must be free: not on the server that runs the k3s install.

**Domains**, all pointing to the server: `example.com` (site), `img.example.com` (images) and,
with `storage.yaml`, `files.example.com` (files).

## The environment

Run this once, on any machine with `openssl`, and keep the result in a password manager:

    deploy/docker/env.sh example.com

It prints one block with new secrets. Each stack gets only the variables that its file names, so that
one stack never holds the passwords of another. This prints them for `postgres`:

    grep -oE '\$\{[A-Z0-9_]+' deploy/docker/postgres.yaml | cut -c3- | sort -u |
      while read -r name; do grep "^$name=" .env; done

Fill in at least one way to
sign in: GitHub, Discord, Google, GitLab, Microsoft, Modrinth or Steam. [docs/sign-in.md](../../docs/sign-in.md)
shows for each of them where to get the ID and the secret.

Every image comes from the `latest` tag, which CI moves after it tested and scanned a change.
To stay on one version set `TAG=<commit>`; CI builds only the services a commit changed, so pick
a commit that changed `platform/`, or leave it at `latest`.

## Dokploy

1. On the server, once:

       docker network create modkitsu
       docker network create --internal modkitsu-sealed

   The second one has no way to the internet. The scanner, which opens files nobody has
   checked, lives there.
2. Make a project. For each file of the table, in that order: **Create Service**, **Compose**,
   provider **Raw**, paste the file, paste its variables under **Environment**,
   **Deploy**. Leave "Isolated Deployment" off: the stacks find each other by service name on
   the network `modkitsu`.
3. Add the domains (tab **Domains**), with HTTPS and a certificate, then deploy those stacks
   again:

   | Stack | Service | Host | Port |
   | --- | --- | --- | --- |
   | app | `envoy` | `example.com` | 80 |
   | app | `envoy` | `img.example.com` | 80 |
   | storage | `rustfs` | `files.example.com` | 9000 |

4. Continue with "First start".

Envoy and RustFS also listen on `127.0.0.1:8080` and `127.0.0.1:9000` of the server, for a proxy
that runs outside Docker. If something else has those ports, set `ENVOY_BIND=127.0.0.1:18080` or
`STORAGE_BIND=127.0.0.1:19000`.

## Engines over HTTPS

By default the app reaches its engines on the network `modkitsu`. The ones that speak HTTP can have
a domain of their own instead, so that they may also move to another server:

| Stack | Service | Port | Environment |
| --- | --- | --- | --- |
| meilisearch | `meilisearch` | 7700 | `MEILI_URL` |
| qdrant | `qdrant` | 6333 | `QDRANT_URL` |
| embedding | `embedding` | 8080 | `EMBED_URL` |
| clickhouse | `clickhouse` | 8123 | `CLICKHOUSE_URL` |
| novu | `novu-api` | 3000 | `NOVU_URL` |
| storage | `rustfs` | 9000 | `S3_ENDPOINT` |
| imgproxy | `imgproxy` | 8080 | `IMAGES_HOST`, in place of the domain on `envoy` |

Write `https://<domain>` in the environment (`IMAGES_HOST` takes the host alone) and deploy the app
stack again. Then anyone can reach their doors, and only the keys and passwords of the environment
keep them shut. PostgreSQL, Redis, NATS and ClamAV do not speak HTTP and stay on the network.
Cloudflare's free certificate covers one level: `img-mods.example.com`, not `img.mods.example.com`.

Make the DNS records before the domains. A server that asked for a name too early remembers for up
to 30 minutes that it does not exist, and Let's Encrypt is only asked again when the container
restarts. Until then the services log `no such host` or `network is unreachable`; they go on by
themselves once the name resolves.

An environment made before December 2026 lacks `QDRANT_KEY` and `EMBED_KEY`: add both, each with
the output of `openssl rand -hex 24`, and deploy `qdrant`, `embedding` and the app again.

## Docker Compose

    git clone https://github.com/SkyTeamExec/modkitsu && cd modkitsu
    deploy/docker/env.sh example.com >deploy/docker/.env    # then fill in the OAuth values
    chmod 600 deploy/docker/.env
    deploy/docker/up.sh storage                             # without "storage" for R2

`up.sh` makes the networks, starts every stack and can be run again at any time. Then point your
own proxy, with TLS, at `127.0.0.1:8080` for the site and the images, and at `127.0.0.1:9000` for
the files. It must keep the `Host` header, set `X-Real-IP` to the visitor's address itself, and
let bodies of 250 MiB through. With Caddy that is all of it:

    example.com, img.example.com {
      reverse_proxy 127.0.0.1:8080 {
        header_up X-Real-IP {remote_host}
      }
    }
    files.example.com {
      reverse_proxy 127.0.0.1:9000
    }

To serve port 80 straight from Envoy instead, set `ENVOY_BIND=0.0.0.0:80`. Only do that behind a
proxy that is the only one to reach it: visitors could otherwise choose their own `X-Real-IP`.
Sign-in needs HTTPS.

## First start

`c` finds a container by its service, whatever Dokploy named the stack:

    c() { docker ps -qf "label=com.docker.compose.service=$1"; }

Make the buckets (with `storage.yaml`; with R2 see below):

    docker exec "$(c file)" /app setup-storage

Open the site and sign in, turn on two-factor in the settings, then make yourself administrator:

    docker exec "$(c identity)" /app grant-admin <username>

Check it from outside with `deploy/smoke/web.sh https://example.com`. Uploads wait for ClamAV,
which takes a few minutes to load on the first start.

## Email

People who turn it on get their notifications by email too; a warning about a malicious file is on
from the start. The address comes from the provider they sign in with.

1. Get a mail server: [docs/sign-in.md](../../docs/sign-in.md#email) has three ways.
2. Fill in `NOVU_URL` and the `SMTP_` values, and start `novu.yaml` like the other stacks (Compose:
   `deploy/docker/up.sh storage novu`). An environment made before v0.2.0 also needs the `NOVU_`
   secrets: take them from the output of `env.sh`.
3. Deploy the app stack again. `docker logs "$(c notification)"` says `novu is ready`: the account,
   the key, the workflows and the mail server were set up without you. Changed `SMTP_` values take
   effect with the next deploy of the app.

Whoever was signed in before v0.2.0 has no address stored until they sign in again.

## Payments

People pay for a server plan themselves, one period at a time, on PayPal's own page. Without these values
nobody can, and an administrator gives plans by hand at `/admin/fleet`.

1. At [developer.paypal.com](https://developer.paypal.com), under Apps & Credentials, make an app. Try it in
   *Sandbox* first: that moves no real money. *Live* has an app and a webhook of its own.
2. In the app add a webhook to `https://example.com/v1/billing/paypal/webhook` with the events
   `Checkout order approved`, `Payment capture completed`, `Payment capture refunded` and
   `Payment capture reversed`.
3. Fill in `PAYPAL_CLIENT_ID`, `PAYPAL_CLIENT_SECRET`, `PAYPAL_WEBHOOK_ID` (the ID of the webhook, not its
   address) and `PAYPAL_MODE` (`sandbox` or `live`) in the environment of the app stack, and deploy it. With
   only some of them the service does not start.
4. Set prices at `/admin/fleet/plans`, and buy one plan yourself. A full refund at PayPal takes back the time
   that was paid; after a partial one, change the plan by hand.

## News on open pages

Open pages and launchers keep a WebSocket to `/v1/live`, which the service realtime answers. It needs no
port and no setting of its own; `<html data-live>` says that a page has one. One replica takes 20,000
connections (`MAX_CONNECTIONS`) in at most 1 GB. A proxy in front must pass WebSockets on, as Traefik and
Cloudflare do. `LIVE_URL`, `LIVE_BIND` and `LIVE_PORT` of older environments do nothing any more: take them
out, and close UDP port 4433.

## Cloudflare

- **Files on this server**: Cloudflare's proxy refuses request bodies over 100 MB on the Free and
  Pro plans, so larger uploads fail through it. Set `files.example.com` to "DNS only".
- **Visitor addresses**: with the proxy on for the site, every visitor seems to come from
  Cloudflare and shares one rate limit. `CLIENT_IP_HEADER=CF-Connecting-IP` fixes that, but only if
  nobody but Cloudflare can reach ports 80 and 443; otherwise anyone can claim any address. That
  rules out a "DNS only" domain on the same server.
- So choose: **R2 for the files and the proxy on** (`CF-Connecting-IP`, firewall open to
  [Cloudflare's ranges](https://www.cloudflare.com/ips/) only), or **files on this server and
  everything "DNS only"** (`X-Real-IP`, the default).
- SSL mode "Full (strict)", with a valid certificate in Dokploy. **Error 526** means that the
  server showed Cloudflare a certificate that is not valid for the domain.

**R2** instead of `storage.yaml`: the comments in the environment block name the values, and
"Production checklist" in the [k3s guide](../../docs/deploy-k3s.md) the buckets, keys and CORS rule. The
scanner may then reach that one host, through its own proxy.

## Moving to another domain

Give the new host everywhere the old one stood (`SITE_HOST`, `IMAGES_HOST`, the engines, the
sign-in callbacks at each provider) and set `OLD_SITE_HOST` to the old one. Envoy then answers on
both, and the domains of the old name stay in Dokploy: installed launchers keep calling `/v1`
there, and addresses of files were handed out with it. Send only its pages on, for example with a
redirect rule in Cloudflare that leaves out `/v1/`. People sign in again: cookies belong to a host.

## Update

Dokploy: **Deploy** on the app stack. Compose: `git pull && deploy/docker/up.sh storage`.
Migrations run first; the site is away for some seconds while containers are replaced. A pasted
file does not follow this repository: paste it again when it changes here.

## Backups

Two things hold data nobody can make again: PostgreSQL and the uploaded files. Keep copies
outside the server, together with the environment block.

    docker exec "$(c postgres)" pg_dumpall -U modkitsu --clean --if-exists | gzip >modkitsu-$(date +%F).sql.gz

To restore, stop the app stack, start an empty `postgres` stack and:

    gunzip -c modkitsu-<date>.sql.gz | docker exec -i "$(c postgres)" psql -U modkitsu -d postgres

`current user cannot be dropped` and `role "modkitsu" already exists` are expected. Then deploy
the app stack. Files are in the volume of `rustfs` (`docker volume ls`). Search is
rebuilt with `docker exec "$(c search)" /app reindex`; statistics live in ClickHouse.

A dump loses what happened since it was made. The k3s install archives continuously instead.

## Telemetry elsewhere

Instead of `observability.yaml`, any service that takes OTLP over HTTP works. For Grafana Cloud, open your stack in the
portal, choose **Configure** on the OpenTelemetry tile and make a token. It shows two values for the environment of the
app stack:

    OTEL_ENDPOINT=https://otlp-gateway-<region>.grafana.net/otlp
    OTEL_HEADERS=Authorization=Basic%20<what it shows after Basic>

`OTEL_HEADERS` is the value of its `OTEL_EXPORTER_OTLP_HEADERS`, without quotation marks. A service that wants a bearer
token gets `Authorization=Bearer%20<token>`. Deploy again afterwards. `docker logs` of any service says
`"msg":"telemetry"` with the reason while it is refused: 401 is the token, 404 the address.

The scanner opens files of strangers, so it is not given the token and cannot reach that address. Its logs stay in
`docker logs`.

## What it does not do

One server and one copy of each service: no rolling updates, and an engine that stops takes its
part of the site with it. `observability.yaml` has no alert rules. For those, use k3s.

## Test

`deploy/e2e/docker.sh` starts everything on a throwaway machine the way Dokploy does (each file
parsed and written again, Traefik with TLS in front) and goes from upload through scan and review
to download. It replaces sign-in with a fake provider: never run it on a real server.
