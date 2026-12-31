<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/social/readme-dark.png">
  <img src="brand/social/readme-light.png" alt="ModKitsu: mods, plugins and packs for Minecraft: Java Edition. A fox carries a crate over green hills." width="100%">
</picture>

<br>

[![CI](https://github.com/SkyTeamExec/modkitsu/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/SkyTeamExec/modkitsu/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/SkyTeamExec/modkitsu?color=f2701d)](https://github.com/SkyTeamExec/modkitsu/releases)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-13232b)](LICENSE)
[![API: MIT](https://img.shields.io/badge/API-MIT-2f6b7c)](api/)

**An open source home for Minecraft: Java Edition content.**<br>
Find, publish and download mods, plugins, modpacks, resource packs and data packs.

[Website](https://modkitsu.com) · [Documentation](docs/README.md) · [Host it yourself](deploy/docker/README.md) · [API](api/openapi.yaml) · [Contribute](CONTRIBUTING.md) · [Discord](https://discord.gg/uwvSB4zKtS)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/home-dark.webp">
  <img src="docs/images/home.webp" alt="The home page: a search field over a fox and a pile of crates">
</picture>

## What it does

- **Search by name or by meaning.** "make caves scarier" finds the right mod even if none is called
  that. Filter by Minecraft version, loader, side and category.
- **Scan before anyone downloads.** Every file waits in quarantine for archive checks, ClamAV, YARA
  rules and an analysis of its class files. What looks suspicious goes to a person.
- **Publish together.** Teams and organizations with roles, drafts, changelogs, galleries,
  dependencies, statistics and revenue sharing (payouts are switched off for now).
- **Moderate fairly.** Reports, reasons for each decision, and appeals that somebody else decides.
- **Play it.** A small [launcher](launcher/README.md) for Windows, macOS and Linux installs the game with its mods,
  and wears the skin you drew.
- **Run a server.** Add your own Linux machine as a node, then make servers with Paper, Fabric, Forge and more:
  console, files, snapshots, mods, and `server.properties` as a form. A relay lets players in without an open port.
- **Play together.** A list of public servers and invitations by link. The launcher makes an instance for the
  server, installs its mods, warns of those that no site knows, and joins.
- **Feel at home.** Light and dark, themes for four seasons, and a fox that walks along the page.
  It works with a keyboard, with reduced motion, and can be read without JavaScript.

| Explore | A project |
| :---: | :---: |
| <img src="docs/images/search.webp" alt="Search with filters for loader, side and Minecraft version"> | <img src="docs/images/project.webp" alt="The page of a mod with its description, versions and gallery"> |

<sub>The screenshots show the sample data of the development server, not real projects or numbers.</sub>

## Try it

**The website with sample data.** Needs [Bun](https://bun.sh), and nothing else has to run:

```sh
git clone https://github.com/SkyTeamExec/modkitsu && cd modkitsu/web
bun install && bun run dev        # http://localhost:5173
```

**Everything**, with real services and engines. Needs Docker and about 6 GB of RAM:

```sh
docker compose -f deploy/compose.yaml up -d --wait --build        # http://localhost:8080
```

**On your own server**, with Docker Compose, Dokploy or k3s: [choose a way](docs/README.md#run-your-own).

## How it is built

```mermaid
flowchart LR
  visitor([Visitor]) --> envoy[Envoy]
  envoy --> web[Web · SvelteKit on Bun]
  envoy --> services
  web --> services
  subgraph services [Twelve services in Go]
    direction TB
    a[identity · catalog · file] ~~~ b[scan · moderation · search] ~~~ c[community · notification] ~~~ d[analytics · revenue] ~~~ e[fleet · realtime]
  end
  services <-->|events| nats[(NATS JetStream)]
  services --> pg[(PostgreSQL, one database each)]
  services --> engines[(Meilisearch · Qdrant · ClickHouse · Redis)]
  services --> files[(S3 storage)]
```

A service never reads the database of another one: they ask over gRPC with mutual TLS, or listen to
events. More in [docs/architecture.md](docs/architecture.md).

| Folder | What is in it |
| --- | --- |
| [`services/`](services/) | one directory per service |
| [`platform/`](platform/) | what the services share: configuration, HTTP, database, events, tests |
| [`agent/`](agent/), [`relay/`](relay/) | what runs on the machines of servers, and what carries players to them |
| [`web/`](web/) | the website |
| [`launcher/`](launcher/) | the desktop launcher |
| [`api/`](api/) | OpenAPI and protobuf, under the MIT license |
| [`deploy/`](deploy/) | Compose, Dokploy, the Helm chart, backups, smoke, end-to-end and load tests |
| [`brand/`](brand/) | logo, mascot, pictures for sharing and for printing |

## Taking part

Bug reports, ideas and pull requests are welcome: start with [CONTRIBUTING.md](CONTRIBUTING.md). Found
a security problem? Please [report it privately](SECURITY.md), not in an issue.

<img align="right" src="brand/mascot/hello.webp" alt="" width="170">

## License

Copyright (C) 2026 ModKitsu contributors.

- The platform is [AGPL-3.0](LICENSE).
- [`api/`](api/), with the code generated from it, is [MIT](api/LICENSE), so clients of any license can
  be built on it.
- The name "ModKitsu", the logo and the mascot are not licensed; a fork needs its own. What you may do
  with them is in [brand/](brand/README.md).
- Dependencies keep [their own licenses](THIRD_PARTY_LICENSES.md).

ModKitsu is not an official Minecraft product. It is not approved by or associated with Mojang or
Microsoft.
 