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
