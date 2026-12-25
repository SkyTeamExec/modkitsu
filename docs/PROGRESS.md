# Progress

| Stage | Branch | Status |
| --- | --- | --- |
| 1. Foundation | stage-01-foundation | code done; CI unverified on GitHub |
| 2. Identity | stage-02-identity | done in the sandbox; real OAuth apps and R2 untested |
| 3. Catalog and file | stage-03-catalog-file | done in the sandbox (compose); not deployed to k3s, R2 untested |
| 4. Scan and moderation | stage-04-scan-moderation | done in the sandbox (compose, real ClamAV and yara); not deployed to k3s, R2 untested |
| 5. Search | stage-05-search | done in the sandbox (compose, real Meilisearch, Qdrant and e5 model); not deployed to k3s |
| 6. Web | stage-06-web | done in the sandbox (compose, both main flows in Playwright); not deployed to k3s, real OAuth and R2 uploads untested |
| 7. Community and notification | stage-07-community-notification | done in the sandbox (compose, follow/comment/warn/erase flow in Playwright); no email reaches anybody yet (no addresses); not deployed to k3s |
| 8. Analytics and revenue | stage-08-analytics-revenue | done in the sandbox (compose, real ClickHouse, `deploy/e2e/revenue.sh`); no ad network, payouts off; not deployed to k3s |
| 9. Landing page | stage-09-landing | done in the sandbox (compose, Playwright, Lighthouse); GSAP's licence next to AGPL-3.0 needs a lawyer; not deployed to k3s |
| 10. Hardening | stage-10-hardening | first part done in the sandbox (compose); load tests and k3s deploy open |

## Stage 1 tasks

- [x] 1 config and HTTP server
- [x] 2 database and migrations
- [x] 3 outbox, relay, consumer
- [x] 4 telemetry
- [x] 5 ping service and local environment
- [x] 6 k3s and Envoy Gateway
- [x] 7 CI and deploy

## Stage 2 tasks

- [x] A identity service, platform/auth, platform/ratelimit, fake OAuth
- [x] B compose, chart, Redis, identity database, backup and restore test, `reset-mfa`

## Stage 3 tasks

- [x] A catalog service: projects, teams, draft versions, images, gRPC upload authorization
- [x] B file service: presigned quarantine uploads, hashing, public bucket
- [x] C compose, chart, cluster databases, smoke scripts, OpenAPI, modpack format

## Stage 4 tasks

- [x] A scan worker: archive checks, ClamAV, YARA, class-file analysis (fuzzed), `scan rescan`
- [x] B moderation: queue, decisions, reports, appeals; catalog and file consumers
- [x] C compose, chart (`worker`, `tmpSizeLimit`, `egressCIDRs`), ClamAV manifest, `deploy/e2e/scan.sh`

## Stage 5 tasks

- [x] A catalog gRPC: `GetSearchDocument`, `ListPublicProjects`
- [x] B search service: indexing, hybrid search, similar, `search reindex`
- [x] C compose, chart, `deploy/cluster/search.yaml`, `deploy/e2e/search.sh` (shares `e2e/lib.sh` with `scan.sh`)

## Stage 6 tasks

- [x] A design system, app shell, public pages, sign-in and 2FA, imgproxy, Envoy in compose, chart, CI job, `deploy/e2e/web.sh`
- [x] B settings, creator dashboard, moderation pages, report form; the upload and moderation flows in Playwright

## Stage 7 tasks

- [x] A catalog: invitations need consent, deleted accounts erased, downloads of signed-in people recorded, malicious published files announced; file and moderation erase too
- [x] B community service (follows, comments) and notification service (preferences, inbox, Novu hand-over)
- [x] C web (follow, comments, inbox, preferences, invitations, leave team), compose with the `novu` profile, chart values, `deploy/cluster/novu.yaml`, smoke scripts

## Stage 8 tasks

- [x] analytics service (buffer, ClickHouse, closing days, statistics); catalog records every download and counts closed days
- [x] revenue service (rates, append-only ledger, settlement, reversal); catalog `ListShares`
- [x] web statistics, revenue and admin pages; compose, chart, ClickHouse manifest, smoke scripts, `deploy/e2e/revenue.sh`

## Stage 9 tasks

- [x] four-scene story on `/`, pages `/about` and `/creators`, original SVG drawings
- [x] GSAP on those three pages only; Motion for the filtered list, the tab line and the drawer
- [x] reduced motion, no JavaScript, keyboard, axe, layout shift and "no other page loads GSAP" in `web/e2e/landing.spec.ts`
- [x] `THIRD_PARTY_LICENSES.md`
- [x] cause of the failed search tests of stage 8 (see Decisions)

Lighthouse 12, simulated slow phone and desktop, compose stack in the sandbox:

| Page | LCP phone / desktop | CLS | Total blocking time phone / desktop | Slowest scripted interaction phone (4x slower CPU) / desktop |
| --- | --- | --- | --- | --- |
| `/` | 2.4 s / 0.6 s (2.2 to 2.4 s in three runs) | 0 | 60 / 0 ms | 24 / 16 ms |
| `/about` | 1.9 s / 0.5 s | 0 | 0 / 0 ms | 24 / 24 ms |
| `/creators` | 2.0 s / 0.5 s | 0 | 10 / 0 ms | 24 / 32 ms |

## Stage 10 tasks

- [x] stage 8 review: days close only once the download events are in; rate changes log old and new; projects with nothing published leave the list and search
- [x] mutual TLS on internal gRPC (`platform/mtls`), cert-manager certificates, throwaway ones in compose
- [x] services run as `<name>_app`, not the owner; `serve` refuses a role that could rewrite audit logs or the ledger
- [x] dashboard and alert rules (`deploy/observability/`), NATS and node exporters
- [x] CI: actionlint, promtool, Trivy (dependencies, images), SBOM, keyless cosign on `main`
- [x] MIT licence for `api/`, runbooks (`docs/runbooks/`)
- [ ] load tests, k3s deploy, restore and rollback drills on it

## Decisions

- Stage 10: a public project without a published version keeps its visibility and is only filtered out of listings and search, so it returns by itself.
- Stage 10: there is no flag to turn mTLS off. Without certificates gRPC works on loopback addresses only; compose uses real certificates from `deploy/dev/certs`.
- Stage 10: append-only tables are recognised by their TRUNCATE trigger; `migrate` (with `DATABASE_RUNTIME_ROLE`) grants after each run.
- Stage 10: queue depth and dead letters come from a NATS exporter, not from the services, so they are seen while a service is down.
- Stage 10: metrics carry the host name as instance, or two replicas would write one series.

- Stage 9: scenes hold still with CSS `position: sticky`, not ScrollTrigger's `pin`: the space is there from the first paint, so nothing shifts and scrolling stays the browser's. The server renders every picture finished; GSAP only winds it back.
- Stage 9: the mascot stays out of the scan scene, since it is not used around security.
- Stage 9: small style sheets are inlined with the CSP nonce (`inlineStyleThreshold`): as nine requests they put the LCP of `/` on a phone at 2.6 s.
- Stage 9: `deploy/e2e/web.sh` failed in stage 8 because of a product bug, not timing. `/v1/search` answered `null` instead of empty lists for a public project without a published version, and every result page holding one answered 500 (the web log has four of these errors from that time, and no 429 or search error). The database held one such project, left by hand testing; a rejection after publication leads to the same state. It passed on rerun once newer projects had pushed that one further back. search now answers empty lists.

- Stage 8: ClickHouse 26.8.75.5 LTS through its HTTP interface; no driver dependency.
- Stage 8: events wait in a PostgreSQL table (which also drops repeats) until written to ClickHouse in batches. The permanent daily rollups are in analytics' PostgreSQL, so losing ClickHouse loses only raw events (13 months).
- Stage 8: a UTC day closes six hours after it ends and is then final; later events are stored, not counted. `analytics close <from> [to]` closes by hand.
- Stage 8: valid downloads are one per visitor, version and day; views one per visitor, project and day. Bots by user agent, and visitors with more than 200 projects viewed or 1000 versions downloaded in a day, are left out. The visitor hash is salted daily in Redis and the salt expires with the day.
- Stage 8: revenue splits by valid views, then by `share_bps` as it is at settlement (catalog keeps no history of shares). Largest remainder; a deleted account's part and any unassigned part go to the platform.
- Stage 8: `/v1/views` is for the web server only (shared `INGEST_TOKEN`), not routed by the gateway; the team's own page views do not count. Link preload on hover is off so that hovering is not a view.

- Stage 7: Novu 3.21.0, the newest tag of `api` and `worker` on ghcr.io (the upstream compose file names 3.22.0, which was not published). Verified against it in the sandbox: a comment reached Novu as an in-app message, account deletion removed the subscriber, the email workflow is created (and reports the missing mail provider).
- Stage 7: an invited member has no rights, no share and is not listed; the owner sets the share after they accept. Members that existed before count as accepted.
- Stage 7: the inbox is served by notification itself, so the site works without Novu. Email is off by default.
- Stage 7: ModKitsu stores no email addresses, so Novu gets none and mails nothing. Collecting them means asking GitHub and Discord for the email scope: a product and privacy decision that is not taken here.
- Stage 7: deleting an account anonymises what belongs to a project (version authors, uploads, reports, appeals) and removes what belongs to the person (follows, comments, memberships, notifications, preferences, download records, the Novu subscriber). A sole owner's role goes to the highest other member.
- Stage 7: a comment notification carries no name or text, so nothing about its author is copied out of community.
- Stage 7: `revenue.period.settled.v1` is consumed as `{period, user_ids}`; stage 8 has to publish that shape.
- Stage 7: additions to the design: gRPC `catalog.GetProjectAccess`/`ListDownloaders`, `catalog.version.blocked.v1`, `POST /v1/projects/{id}/members/accept`, `GET /v1/me/invitations`, `GET /v1/projects/{id}/follow`.
- Stage 6: the web app calls services directly with the visitor's address in `X-Forwarded-For`; through Envoy all visitors would share one rate limit.
- Stage 6: `api/openapi.yaml` gained response schemas; `web/src/lib/api/schema.d.ts` is generated from it and CI fails when they differ.
- Stage 6: additions to the API for the web app: `GET /v1/projects/{slug}` also takes an id and tells a member their `member_role`; `GET /v1/users/{user}` (signed in) finds a person by name or id; `GET /v1/moderation/items/{id}`; decisions carry the state of their appeal.
- Stage 6: a failed or cancelled sign-in sends browsers (`Accept: text/html`) to `/signin?problem=`; other clients still get JSON.
- Stage 6: `file setup-storage` sets the CORS rule of the quarantine bucket when `S3_CORS_ORIGIN` is set (compose). The production key may not change buckets, so R2 gets the rule by hand (README).
- Stage 6: the QR code for two-factor is made on the web server with `uqr` (no dependencies), so the key reaches no other site.
- Stage 6: status pages poll (2 s while scanning, 15 s while a person decides) instead of holding connections open.
- Stage 6: moderation pages answer 404 to people without the role and lead staff without two-factor to the security settings; the services check both again.
- Stage 6: dependencies in version lists also carry `project_slug` and `project_title`, only for public and unlisted projects.
- Stage 6: small interactions use CSS transitions; the Motion library is not installed because nothing needed it. Light and dark follow the system, without a switch.
- Stage 6: images in Markdown become links: loading them would tell another host who reads the page. The gallery is for pictures.
- Stage 6: download counts and sorting by them stay off the pages until something counts downloads (stage 8).
- Stage 6: image format is part of the signed URL (AVIF with WebP fallback), so a CDN can cache it without `Vary`.
- Stage 6: the gateway-wide limit went from 300 to 6000 requests a minute, since pages and their assets now pass through it.
- Stage 5: events only mark a project as pending; one worker copies what catalog says now. Event order does not matter and an engine outage delays indexing instead of dead-lettering events.
- Stage 5: Meilisearch alone decides what is returned. Ids only Qdrant found are looked up there with the same filters, so a vector that outlived a hidden project stays unseen.
- Stage 5: `sort=downloads|updated` and an empty `q` rank keyword matches only; meaning is fused into `sort=relevance`, over the best 100 of each engine.
- Stage 5: `game_version` with `loader` must hold for one published version; `side=client|server` includes `both` versions.
- Stage 5: similar projects answer 503 while Qdrant is down.
- Stage 5: Meilisearch has no aliases, so reindex swaps indexes there and switches the alias in Qdrant.
- Stage 5: Meilisearch v1.60.2, Qdrant v1.21.0, text-embeddings-inference cpu-1.10.1 with `intfloat/multilingual-e5-small` at revision `614241f`.
- Stage 4: moderation is the only publisher: clean files of established creators are approved automatically; `moderation.decision.made.v1` also announces `in_review`.
- Stage 4: the scanner has no internet in compose or k3s; in k3s it reads R2 through `scan-egress`, a proxy that only reaches the host of `S3_ENDPOINT`.
- Stage 4: appeals need the uploader role or above (maintainer for a hidden project), checked through `AuthorizeUpload`. A rejection for a malicious file can be appealed but not accepted. No approval of any kind goes through unless every file has a clean or suspicious verdict.
- Stage 4: events carry their own time and late ones lose: verdicts, blocks, decisions, hide/restore. A malicious result still takes its versions down when an unblock overtook it. `services/pipeline` checks the public-file invariant under shuffled delivery.
- Stage 4: the dead-letter limit for a handler that kills the process uses a running mark in `processed_events`, not the delivery count alone, so a database outage does not dead-letter the backlog.
- Stage 4: additions to the design: `scan.rescan.requested.v1`, `GET /v1/moderation/appeals` and `.../{versions,projects}/{id}/decisions`.
- Stage 4: the scanner tests need the `yara` program (CI installs it); build all compose images one at a time on a small machine (parallel builds thrashed the 8 GB sandbox).
- Stage 3: projects cannot leave `draft` until a version is published, so nothing is public unreviewed.
- Stage 3: moderators and admins (with two-factor) can read drafts and hidden projects, and hide or restore them (audited).
- Stage 3: `file.image.uploaded.v1` is an addition: images are type-checked and go straight to `img/<sha512>` in the public bucket, without scan or review.
- Stage 3: the dev and test object store is RustFS 1.1.0; R2 in production.

- Stage 2: per-IP and per-account limits live in the services (Redis), not in the gateway.
- Stage 2: backups use the CloudNativePG Barman Cloud plugin v0.16.0 with cert-manager v1.22.0; `deploy/backup/enable.sh` turns them on.
- Stage 2: verified in the sandbox: compose fake login and `/v1/me`, identity on k3s (`deploy.sh` smoke), `restore-test.sh` with PITR against RustFS 1.1.0.

- Tests run in a Docker cloud sandbox (`scripts/sbx.sh`); the Windows host has no Docker.
- PROMPT.md was recovered byte-for-byte from the chat paste, then split with the awk commands in it.

- `platform/service` (not in the plan's file table) holds the serve/migrate lifecycle shared by all services.
- `outbox.next_attempt_at` is a column beyond the design: it stops a rejected row from starving the others.
- k3s deploy verified in the cloud sandbox, not on a VPS. `deploy.sh` rollback tested there for a failing `/readyz` and a failing smoke test: old version kept serving (no 5xx).
- `golang.org/x/net` raised to 0.64.0 (GO-2026-7051).

## Last commit

see `git log` of stage-09-landing (not pushed).

## Not verified

- Stage 10: cert-manager certificates and their renewal, the database roles under CloudNativePG, the migrate Jobs with `<service>-migrate-env`, the exporters and mounts of `deploy/cluster/observability.yaml`: rendered and linted, never applied to a cluster.
- Stage 10: the backup and WAL alerts use metric names read from the sources of plugin-barman-cloud v0.16.0 and CloudNativePG 1.31.0; no running stack has shown them. On k3s: `curl -s localhost:9090/api/v1/label/__name__/values` in the lgtm pod.
- Stage 10: the CI jobs (Trivy, SBOM, cosign) have not run on GitHub; the real-restore runbook has not been rehearsed.
- Stage 9: real phones, Safari and Firefox; field INP (only a scripted trace in Chromium); screen readers by ear.
- Stage 8: k3s deploy of analytics, revenue and `deploy/cluster/clickhouse.yaml`; ClickHouse memory and disk under load; event volume beyond a test run; the salt's expiry across a real midnight; settlements with thousands of projects.
- Stage 7: k3s deploy of community, notification and `deploy/cluster/novu.yaml` (never applied to a cluster); Novu sending real email (no provider, no addresses), its idempotency on a repeated trigger; fan-out to very many followers.
- Stage 6: k3s deploy of web and imgproxy; the image domain and its route (needs the domain); the 4 GiB limit of the embedding server there; uploads near 250 MiB through a browser.
- Stage 5: k3s deploy of search, Meilisearch, Qdrant and the embedding server (non-root users, memory limits, model download); search quality and latency at scale (the 300 ms p95 target is stage 10).
- Stage 4: k3s deploy of scan, moderation and ClamAV; files near the 250 MiB limit (time and memory); freshclam updates; detection of real malware; replay of a dead-lettered scan by `rescan` against a real outage.
- Stage 3: R2 (signed `Content-Length` on presigned PUT, copy headers), browser CORS, k3s deploy of catalog and file and their regex routes.

## Known gaps

- `complete` of a 250 MiB upload took 3.8 s through the gateway in the sandbox (limit 30 s), so it stays synchronous; a slower disk or store could differ.
- Alerts are shown in Grafana and Prometheus only: nothing sends them anywhere (no Alertmanager or contact point).
- Projects indexed before stage 10 with nothing published stay in search until `search reindex`.
- The web server exports no metrics, so error rate and latency cover the Go services only.
- `web.sh` "results continue on the next page" failed once: with `sort=updated`, a project published by a parallel test shifted one onto both pages. It passed on the next two runs.
- CI scans with Trivy and fails on a fixable HIGH or CRITICAL finding, so a new advisory in a base image can turn `main` red.
- GSAP is not open source: a lawyer must review shipping it with AGPL-3.0 code (`THIRD_PARTY_LICENSES.md`).
- The gateway does not compress HTML; Cloudflare will have to.
- Too many sign-in attempts still answer with the API's JSON.
- Profile names cannot be changed: identity has no endpoint for it.
- Moderators see findings and file lists, but cannot download a quarantined file.
- Project pages do not name the team: no public endpoint returns it.
- The download page picks from the newest 500 versions of a project, since the API cannot filter versions.
- Meaning search has no relevance cut-off: a query that matches nothing still returns the nearest projects.
- Download counts rise when a day closes; the public pages do not show them yet.
- Invitations are not checked for an existing account through the API (the web looks the name up), and an invitee is not notified: they see it on their dashboard.
- Downloaders are remembered by account from stage 7 on and only when signed in; earlier or anonymous ones cannot be warned.
- Deleted accounts' ids remain in outbox rows, NATS streams (until their retention ends) and audit logs.
- `/v1/me/export` does not include follows, comments, notifications or preferences.
- A sole owner who deletes their account leaves the project without members.
- Staff cannot suspend or close an account: identity has no route or command for it.
- A creator cannot withdraw a published version: the status `withdrawn` exists, but nothing sets it.
- No SDK is generated from `api/`, and there is no staging namespace (both named in the design).
- A project hidden during a month still earns its share of that month when it is settled. Payouts are off; decide the rule before turning them on.

- Sign-in against real GitHub and Discord; backups against Cloudflare R2; outbound HTTPS under an enforced NetworkPolicy.
- CI and deploy workflows have never run on GitHub (only actionlint and the same commands in the sandbox), including "a failing PR is red" and the image build.
- NetworkPolicy blocking (see task 6 notes).

## Blockers (need the user)

- GitHub: create the repo and push. Then make the GHCR packages public or add an image pull secret.
- VPS: run `deploy/cluster/install.sh`; set repo secrets `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`, `VPS_KNOWN_HOSTS`. The SSH user needs helm, kubectl and read access to the k3s kubeconfig.
- Infisical: fill the `ping-env` Secret.
- Domain and Cloudflare origin certificate before Envoy is made public.
- OAuth apps at GitHub and Discord (client id and secret) for the `identity-env` Secret.
- Cloudflare R2 bucket and keys for backups.

## Task 6 notes

- Verified on real k3s v1.37.4 in the cloud sandbox (`scripts/sbx-k3s.sh`), not on a VPS.
- **Not verified: NetworkPolicy blocking.** The sandbox kernel cannot enforce it (no `xt_physdev`). Test on the VPS: a pod without the service labels must not reach `http://ping/healthz`.
- Envoy is a ClusterIP service until the domain and Cloudflare certificate exist.
