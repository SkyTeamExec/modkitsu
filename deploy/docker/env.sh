#!/usr/bin/env bash
# Prints the environment of every stack in this directory, with new secrets. Keep the
# output in a password manager: running this again makes other secrets, and without
# IDENTITY_KEY and POSTGRES_PASSWORD the database cannot be used.
# usage: deploy/docker/env.sh example.com >deploy/docker/.env
set -euo pipefail
site=${1:?usage: env.sh <site host, as in example.com>}
[[ $site =~ ^[a-z0-9.-]+$ ]] || { echo "only the host: no https://, no path" >&2; exit 1; }
hex() { openssl rand -hex "${1:-24}"; }
key=$(hex 10) secret=$(hex)

cat <<ENV
# Three domains, all to this server.
SITE_HOST=$site
IMAGES_HOST=img.$site
# Only after a move: the old host, so that launchers installed before it keep working (README.md).
OLD_SITE_HOST=
FILES_HOST=files.$site
# Who the visitor is, for rate limits. The proxy in front must set this header itself:
# Dokploy's Traefik does. Behind Cloudflare's proxy: CF-Connecting-IP, and then only
# Cloudflare may reach this server, or anyone can name themselves.
CLIENT_IP_HEADER=X-Real-IP

# Sign-in. Callback URL: https://$site/v1/auth/<provider>/callback, provider being github,
# discord, google, gitlab, microsoft or modrinth. What stays empty is not offered. How to get
# each of them, step by step: docs/sign-in.md
GITHUB_CLIENT_ID=
GITHUB_CLIENT_SECRET=
DISCORD_CLIENT_ID=
DISCORD_CLIENT_SECRET=
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
GITLAB_CLIENT_ID=
GITLAB_CLIENT_SECRET=
MICROSOFT_CLIENT_ID=
MICROSOFT_CLIENT_SECRET=
# Also lets people copy their projects from there.
MODRINTH_CLIENT_ID=
MODRINTH_CLIENT_SECRET=
# From https://steamcommunity.com/dev/apikey; Steam has no callback URL.
STEAM_API_KEY=

# From https://console.curseforge.com, to offer its mods in the launcher. In single quotes: it has
# dollar signs. Empty: the launcher offers ModKitsu and Modrinth.
CURSEFORGE_API_KEY=
# From https://account.mineskin.org, for the public skins. Empty works too, with a lower limit.
MINESKIN_API_KEY=

# To be paid for server plans, from https://developer.paypal.com (Apps & Credentials): all three, or
# none. The webhook goes to https://$site/v1/billing/paypal/webhook, README.md says with which events.
# sandbox moves no real money; live does, and has credentials and a webhook of its own.
PAYPAL_CLIENT_ID=
PAYPAL_CLIENT_SECRET=
PAYPAL_WEBHOOK_ID=
PAYPAL_MODE=sandbox

# Email, only with novu.yaml: set NOVU_URL=http://novu-api:3000 and a mail server that
# speaks TLS, from docs/sign-in.md. SMTP_FROM is the address people see.
NOVU_URL=
SMTP_HOST=
SMTP_PORT=587
SMTP_USER=
SMTP_PASSWORD=
SMTP_FROM=no-reply@$site
# Made for Novu's first start; it keeps them, so do not change them later.
NOVU_PASSWORD=Aa1-$(hex)
NOVU_MONGO_PASSWORD=$(hex)
NOVU_JWT_SECRET=$(hex)
NOVU_ENCRYPTION_KEY=$(hex 16)
NOVU_SECRET_KEY=$(hex)

# News on open pages over WebTransport (QUIC). Empty: the same news over HTTPS. To use it, open the UDP
# port in the firewall and set LIVE_URL=https://$site:4433 and LIVE_BIND=0.0.0.0 (README.md, "WebTransport").
LIVE_URL=
LIVE_BIND=127.0.0.1
LIVE_PORT=4433

# Files, on this server (storage.yaml). For Cloudflare R2 leave storage.yaml out and set
# S3_ENDPOINT=https://<account>.r2.cloudflarestorage.com, S3_PUBLIC_ENDPOINT= (empty),
# S3_REGION=auto, PUBLIC_FILES_URL=https://<domain of the public bucket>, a key that reads and writes both
# buckets, and as SCAN_ key one that only reads the quarantine bucket.
S3_ENDPOINT=http://rustfs:9000
S3_PUBLIC_ENDPOINT=https://files.$site
PUBLIC_FILES_URL=https://files.$site/modkitsu-public
S3_REGION=us-east-1
S3_ACCESS_KEY=$key
S3_SECRET_KEY=$secret
SCAN_S3_ACCESS_KEY=$key
SCAN_S3_SECRET_KEY=$secret
S3_QUARANTINE_BUCKET=modkitsu-quarantine
S3_PUBLIC_BUCKET=modkitsu-public

# Losing it disables every enrolled two-factor.
IDENTITY_KEY=$(openssl rand -base64 32)
# Signs the names to play offline with in the launcher. identity logs its public half when it starts:
# launchers are built with that (launcher/README.md), and a new key needs new launchers.
OFFLINE_LEASE_KEY=$(openssl rand -base64 32)
POSTGRES_PASSWORD=$(hex)
$(for name in IDENTITY CATALOG FILE SCAN MODERATION SEARCH COMMUNITY NOTIFICATION ANALYTICS REVENUE FLEET; do
  echo "${name}_DB_PASSWORD=$(hex)"
done)
CLICKHOUSE_PASSWORD=$(hex)
# Only for the Discord bot (github.com/SkyTeamExec/BotKitsu).
BOTKITSU_DB_PASSWORD=$(hex)
MEILI_KEY=$(hex)
QDRANT_KEY=$(hex)
EMBED_KEY=$(hex)
INGEST_TOKEN=$(hex)
IMGPROXY_KEY=$(hex 32)
IMGPROXY_SALT=$(hex 32)
GRAFANA_PASSWORD=$(hex)

# Where the engines that speak HTTP are. Empty: on the network "modkitsu". To reach them through
# the proxy instead, give each a domain and write https://<domain> here (README.md, "Engines over HTTPS").
MEILI_URL=
QDRANT_URL=
EMBED_URL=
CLICKHOUSE_URL=

# Only with observability.yaml: http://lgtm:4318
OTEL_ENDPOINT=
ENV
