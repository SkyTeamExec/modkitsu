# Architecture

Twelve small services in Go, a website in SvelteKit, and engines that each do one thing.

## Services

| Service | Owns | Does |
| --- | --- | --- |
| identity | accounts, sessions, API tokens | sign-in with OAuth, two-factor, global roles |
| catalog | projects, versions, teams, organizations, lists, seasons | who may publish what, and what fits together |
| file | uploads and stored files | signed uploads, hashes, public addresses |
| scan | scan results | opens every file in isolation and looks for malware |
| moderation | reviews, reports, appeals | the queue and its decisions |
| search | nothing; its indexes can be rebuilt | words from Meilisearch and meaning from Qdrant, fused |
| community | follows, collections, comments | what people say about projects |
| notification | inbox and preferences | tells people; email goes through Novu, which is optional, to the address identity has |
| realtime | none | keeps a WebSocket to every open page and launcher, and tells them what other services say changed |
| analytics | views and downloads in ClickHouse | daily numbers without bots |
| revenue | a ledger that is only added to | shares of advertising income, withdrawals that a person sends |
| fleet | nodes, game servers, their public pages, members, plans and relays | sends typed commands to the agents on people's own machines, and keeps no files, worlds, snapshots or logs of them. Plans are paid for at PayPal |

Two more programs run elsewhere. The **agent** (`agent/`) is on a machine that somebody added as a node; it only
connects outwards, and does only what is in `platform/nodeproto`. A **relay** (`relay/`) carries players to servers
that no port was opened for. Relays connect to each other, so a player can enter at one and leave at another, and goes
on over a third when one of them is gone (`platform/tunnel/session.go`).

On a node the agent is two programs in one file. `modkitsu-agent run` takes the commands and writes down which relays
to connect to; `modkitsu-agent link` (`agent/players/`) carries the players. Replacing the agent restarts the first
and not the second, which moves to a newer version only when nobody plays through it. The Minecraft servers are units
of their own and notice neither.

Who joins a server with the launcher gets the mods it has. Its owner can also give players its scripts and settings
(`config`, `defaultconfigs`, `scripts` and the client side of `kubejs`). It is off until switched on. The agent zips
them and keeps back files that look like they hold a secret (`agent/host/share.go`); the launcher takes only those
folders and kinds of file, and leaves a player's own change alone until the server's file changes.

`ping` is the template that a new service is copied from.

## Rules they keep

- **Each service has its own PostgreSQL database**, and no other service reads it. It has two roles:
  one that migrates and one that serves, which cannot change the schema or rewrite an audit log.
- **Questions go over gRPC** with mutual TLS. **News goes over NATS JetStream**: a service writes an
  event in the same transaction as its data (an outbox), so neither exists without the other.
- **What only makes open pages look again is no event.** After each change that somebody made, `platform/auth` says on
  plain NATS that something of theirs changed (`event.Changed`); nothing is kept, and what is lost shows at the next look.
- **An event may arrive twice.** Whoever listens remembers what it has seen.
- **Search is allowed to fail in part.** If meaning takes longer than 150 ms, the words alone answer.

## The way of a file

```mermaid
sequenceDiagram
  actor C as Creator
  participant F as file
  participant Q as Quarantine bucket
  participant S as scan
  participant M as moderation
  participant P as Public bucket
  C->>F: asks to upload
  F-->>C: signed address
  C->>Q: sends the file
  C->>F: done
  F->>F: hashes it
  Note over C,S: the creator submits the version
  S->>Q: reads it, with no way to the internet
  S->>M: clean, suspicious or malicious
  M->>M: a person looks at new projects and at suspicious files
  M->>F: approved
  F->>P: copies it
```

Nothing in quarantine can be downloaded, and a file that was found malicious is blocked by its hash
everywhere.

## The website

`web/` renders on the server and calls the services directly. It works without JavaScript; what moves
is added on top, with GSAP for the fox and the stories, and Motion for controls. Pages say themselves
whether search engines may list them (`web/src/lib/components/Head.svelte`).

## Engines

PostgreSQL 18, Redis 8, NATS JetStream, Meilisearch, Qdrant with `multilingual-e5-small`, ClickHouse,
ClamAV, imgproxy, Envoy, and any S3-compatible storage (Cloudflare R2, or RustFS on your own server).
Traces, metrics and logs leave through OpenTelemetry.
