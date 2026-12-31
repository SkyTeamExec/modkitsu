# Progress

| Stage | Branch | Status |
| --- | --- | --- |
| 1. Foundation | stage-01-foundation | done; CI passes on GitHub |
| 2. Identity | stage-02-identity | done in the sandbox; real OAuth apps and R2 untested |
| 3. Catalog and file | stage-03-catalog-file | done in the sandbox, R2 untested |
| 4. Scan and moderation | stage-04-scan-moderation | done in the sandbox (compose, real ClamAV and yara), R2 untested |
| 5. Search | stage-05-search | done in the sandbox (compose, real Meilisearch, Qdrant and e5 model) |
| 6. Web | stage-06-web | done in the sandbox (compose, both main flows in Playwright), real OAuth and R2 uploads untested |
| 7. Community and notification | stage-07-community-notification | done in the sandbox (compose, follow/comment/warn/erase flow in Playwright); email since v0.2.0 |
| 8. Analytics and revenue | stage-08-analytics-revenue | done in the sandbox (compose, real ClickHouse, `deploy/e2e/revenue.sh`); no ad network |
| 9. Landing page | stage-09-landing | done in the sandbox (compose, Playwright, Lighthouse); GSAP's licence next to AGPL-3.0 needs a lawyer |
| 10. Hardening | stage-10-hardening | done in the sandbox: every service runs on real k3s, load targets met; no VPS, domain or real accounts yet |
| 11. New look, Compose and Dokploy | stage-11-look-and-compose | done in the sandbox (Playwright; the stacks as Dokploy rewrites them, behind Traefik); runs on a real Dokploy since 2026-12-26 (v0.1.0), at modkitsu.my.id until 2026-12-30 and at modkitsu.com since then (the old name redirects its pages and still answers /v1 for older launchers); the owner signed in there, uploads untested |
| 12. Side navigation, themes, own controls, the fox | stage-12-fox-and-controls | done in the sandbox (Go tests, Playwright with axe in light and dark); the new sign-in providers only against a stand-in |
| 13. Managed lists, tags, relations, organizations | stage-13-tags-and-organizations | done in the sandbox (Go tests, Playwright with axe in light and dark) |
| 14. Copy projects from Modrinth | main | done in the sandbox against a stand-in for Modrinth (Go tests, Playwright); its real API was only read, never with a real account |
| 15. Review of projects, delete, download dialog, live news | main | done in the sandbox (Go tests, Playwright with and without WebTransport); in v0.4.0; WebTransport connects over the internet in production since 2026-12-27; the k3s timeout rule untested |
| 16. Revenue page and withdrawals | main | done in the sandbox (Go tests, Playwright, `deploy/e2e/revenue.sh`); in v0.4.0; every payment method is off, no ad network and no payment provider |
| 17. Calmer pages for projects, inbox, revenue and settings | main | done in the sandbox (Playwright with axe in light and dark); in v0.5.0 |
| 18. Followers, collections, filters for each type | main | done in the sandbox (Go tests, Playwright with axe in light and dark, the snippet with a real Gradle); in v0.5.0, in production since 2026-12-27; needs `search reindex` after upgrading |
| 19. Images in descriptions, news with banners, withdrawals | main | done in the sandbox (Playwright with axe in light and dark, a real imgproxy); in v0.5.1. Upgrading needs the new `deploy/docker/imgproxy.yaml` together with the app; in the cluster run `secrets.sh` again |
| 20. Modrinth projects as cards, organizations in pages, projects made in an organization | main | done in the sandbox (Go tests, Playwright with axe in light and dark, against a stand-in for Modrinth); in v0.5.2, in production since 2026-12-27 |
| 21. Launcher | main | built, and tried for real on Linux in the sandbox and on Windows 11 ([what was tested and what differs from the plan](plans/stage-21-launcher.md), part 12). Never run: macOS, a licensed sign-in, Bedrock. In v0.6.0; v0.7.0 adds filters, full project pages, a window for the site and a nickname change once a week. After v0.7.0, not released: the site's window became pages of the launcher (all that an account is for, two-factor step included, run from the site's own files), Discover looks like the site's search and has all types, the season follows the site, the sidebar chooses the account, and Windows gets an installer of its own with rules to accept (tried on Windows 11 as 0.8.0-1). Its server parts are live since 2026-12-27. Then came capes (stored by identity, so that has to go live before the launcher), a Back button on instances, and updates when the launcher opens, which need the signing key in GitHub. Playing offline needs a Microsoft account here that owns the game and a lease that ModKitsu signed for the one offline name of the account; the launcher does not start the game with a lease that ended, is of somebody else or has a wrong signature ([contract](../launcher/README.md#playing-offline)). Identity signs it with `OFFLINE_LEASE_KEY` (`POST /v1/me/offline-lease`), and the launcher holds the public half (`KEY` in `core/src/offline.rs`); not tried in a real game. Its build for macOS failed in GitHub since `d37ad9b` (two `generate_context!`); mended and compiled for macOS on Linux, not yet run on a Mac. Capes and leases went out with v0.8.0 without a launcher; the changelog of the site says nothing of playing offline until one is released. Then, not released: a title bar of its own, a picture of one's own for an instance (kept on the computer), the running fox while something loads (on the site too), a page that looks like ours when the browser comes back from signing in, 30 free skins (CC0, from the Luanti skin database), no capes but ours, and user names that keep their capitals (still nobody else's in any spelling). Skins could not be worn since Cloudflare sends pictures without their length; mended. Nobody can play until Mojang grants the Minecraft API, and CurseForge is left out until `CURSEFORGE_API_KEY` is set |

Since stage 10 every service, the web app and their engines also run on a real k3s in the sandbox
(`deploy/e2e/cluster.sh`).

## Stage 22: server platform

Fleet service, node agent, servers, console, files, snapshots, plugins and mods, members, relays, plans paid with PayPal,
the pages of the site and those of the launcher are released since v0.11.0. Relays that connect to each other, take over
from one another, choose the fastest way, and show their figures and place on a globe are in v0.12.0. Relays that update
themselves, codes that can be copied and made again, the traffic of each server, and changes that every open page and the
launcher show at once are in v0.13.0. With them comes a repair for the agent: a server that
crashed, or was ended by typing `stop`, was started and stopped again until systemd gave up; Forge servers in Docker or
Podman with Minecraft 1.17 could not be made at all. Nodes get it when their agent is updated, a server at its next start. What is left and where the work differs from the plan: [plans/stage-22-server-platform.md](plans/stage-22-server-platform.md).

Deploying needs `FLEET_DB_PASSWORD` in the app stack's environment. The three `PAYPAL_` values let people pay
([how](../deploy/docker/README.md#payments)); without them plans are only given by hand. In
PayPal's sandbox a payment was approved, taken once and refunded; its signed webhook and a live account were not tried.
The platform stays hidden until an administrator opens it at `/admin/fleet`. Relays run on
machines of their own ([runbook](runbooks/relay.md)). Agents update themselves only once the owner made the key
([runbook](runbooks/agent-release.md)).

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
- [x] load test with 1M projects and 100M events (`deploy/load/README.md`): search p95 at most 56 ms, read API p95 at most 12 ms
- [x] k3s from an empty cluster following README: install, secrets, all services, smoke scripts, both main flows, rolling restart (561 requests) and a bad release (8921 requests) without a 5xx, point-in-time restore in 99 s, mTLS refusing wrong certificates (`deploy/e2e/cluster.sh`)
- [x] review of stage 9 and 10 and of the whole repository; findings fixed or listed under Known gaps

## Stage 11 tasks

- [x] A web: warm theme, top navigation, hero, Host Grotesk; GSAP for the story, Motion for small interactions
- [x] B `deploy/docker`: a stack per engine, one for ModKitsu with Envoy on port 80, no TLS
- [x] C `deploy/e2e/docker.sh`, guide, `latest` images from CI

## Stage 12 tasks

- [x] A identity: Google, Microsoft, GitLab and Steam; pictures, profile editing, public profiles, list of people
- [x] B catalog: downloads of the week, authors, projects of a person; search: page numbers and total
- [x] C web: light and dark theme, landscape behind the page, header, folding sidebar, Ctrl+K, page transitions
- [x] D web: lists, months, numbers, files, tooltips, messages and questions of our own
- [x] E web: the fox (`web/src/lib/fox`)
- [x] F web: top 10 and popular this week, download counts, `/charts`, `/users/[name]`, `/library`, `/help`, `/developers`, `/admin/users`
- [x] G sample data, tests, settings, docs
- [x] I search: several values for each filter, on the right; pages for every list
- [x] J identity: several providers for one account
- [x] K web: new dashboard, revenue, inbox and settings; `/news`, `/changelog`, `/legal` with seven drafts

## Stage 13 tasks

- [x] Lists of loaders, Minecraft versions, categories and disclosures, managed at `/admin/tags`
- [x] Categories, featured categories and disclosures of a project; category filter
- [x] What a project needs and what depends on it
- [x] Organizations with members, projects and a picture
- [x] Long lists of choices open in a small box that scrolls
- [x] Seasons: snow, lunar, spring, summer, autumn, halloween, newyear, ramadan, earth, minecraft and anniversary, each with things of its own in the landscape, turned on and off at `/admin/seasons`, by hand or by a schedule of dates
- [x] A new animation for lists and menus

## Decisions

- Stage 13: the reasons are in `docs/plans/stage-13-tags-and-organizations.md`. The web server keeps the lists for 30 seconds, so with several replicas a change shows on the others that much later.
- Stage 13: the loader icons are our own drawings, not the official logos. An administrator can put those in, if their owners allow it.

- Stage 12: SvelteKit 3.7 puts a page on the screen even when a newer navigation overtook it during `onNavigate`. `web/src/lib/travel.ts` never resolves an overtaken one. Found by going back at once in a test.
- Stage 12: before the legal pages apply, somebody has to fill what they mark as open: operator, law, minimum age, contact addresses for notices, privacy and security.
- Stage 12: the reasons are in `docs/plans/stage-12-fox-and-controls.md`. GSAP is no longer limited to three pages: the fox uses it once the page is idle.
- Stage 12: SvelteKit 3 replaced `data-sveltekit-keepfocus` and `-noscroll` by `data-sveltekit-reset="false"` and ignored the old names, so changing a filter lost the keyboard's place. Found by the new keyboard test.
- Stage 11: the scenes no longer hold still while scrolling; they play as they pass, so scrolling is never held up.
- Stage 11: Dokploy's raw files cannot mount files, and Docker refuses inline `configs` in a read-only container, so Envoy and the scanner's proxy get their configuration through `command`.
- Stage 11: Envoy finds services as `<name>.modkitsu`, because Dokploy also joins it to a network where another app may have a service of the same name.
- Stage 11: `bun run dev` without a `.env` runs on sample data (`web/dev`). It lives in the dev server, not in the browser's storage: pages are rendered on the server, which cannot read that. Its types come from the API description, so `bun run check` fails when the two differ.
- Email (2026-12-26, asked for by the owner): identity keeps the address a provider confirms, per linked provider, and gives it to notification alone (`GetEmail`, checked by certificate). Microsoft only for personal accounts, as tenant administrators can write any address. It never finds an account. `deploy/docker/novu.yaml` registers one account, closes registration, and notification does the rest. Only security warnings are mailed unasked.

- Stage 10: a public project without a published version keeps its visibility and is only filtered out of listings and search, so it returns by itself.
- Stage 10: there is no flag to turn mTLS off. Without certificates gRPC works on loopback addresses only; compose uses real certificates from `deploy/dev/certs`.
- Stage 10: append-only tables are recognised by their TRUNCATE trigger; `migrate` (with `DATABASE_RUNTIME_ROLE`) grants after each run.
- Stage 10: queue depth and dead letters come from a NATS exporter, not from the services, so they are seen while a service is down.
- Stage 10: metrics carry the host name as instance, or two replicas would write one series.

- Stage 9: scenes hold still with CSS `position: sticky`, not ScrollTrigger's `pin`: the space is there from the first paint, so nothing shifts and scrolling stays the browser's. The server renders every picture finished; GSAP only winds it back.
- Stage 9: the mascot stays out of the scan scene, since it is not used around security.
- Stage 9: small style sheets are inlined with the CSP nonce (`inlineStyleThreshold`): as nine requests they put the LCP of `/` on a phone at 2.6 s.
- Stage 9: `deploy/e2e/web.sh` failed in stage 8 because of a product bug, not timing. `/v1/search` answered `null` instead of empty lists for a public project without a published version, and every result page holding one answered 500 (the web log has four of these errors from that time, and no 429 or search error). The database held one such project, left by hand testing; a rejection after publication leads to the same state. It passed on rerun once newer projects had pushed that one further back. search now answers empty lists.

- Stage 8: ClickHouse 26.8.76.5 LTS through its HTTP interface; no driver dependency.
- Stage 8: events wait in a PostgreSQL table (which also drops repeats) until written to ClickHouse in batches. The permanent daily rollups are in analytics' PostgreSQL, so losing ClickHouse loses only raw events (13 months).
- Stage 8: a UTC day closes six hours after it ends and is then final; later events are stored, not counted. `analytics close <from> [to]` closes by hand.
- Stage 8: valid downloads are one per visitor, version and day; views one per visitor, project and day. Bots by user agent, and visitors with more than 200 projects viewed or 1000 versions downloaded in a day, are left out. The visitor hash is salted daily in Redis and the salt expires with the day.
- Stage 8: revenue splits by valid views, then by `share_bps` as it is at settlement (catalog keeps no history of shares). Largest remainder; a deleted account's part and any unassigned part go to the platform.
- Stage 8: `/v1/views` is for the web server only (shared `INGEST_TOKEN`), not routed by the gateway; the team's own page views do not count. Link preload on hover is off so that hovering is not a view.

- Stage 7: Novu 3.21.0, the newest tag of `api` and `worker` on ghcr.io (the upstream compose file names 3.22.0, which was not published). Verified against it in the sandbox: a comment reached Novu as an in-app message, account deletion removed the subscriber, the email workflow is created (and reports the missing mail provider).
- Stage 7: an invited member has no rights, no share and is not listed; the owner sets the share after they accept. Members that existed before count as accepted.
- Stage 7: the inbox is served by notification itself, so the site works without Novu. Email is off by default.
- Stage 7: ModKitsu stores no email addresses, so Novu gets none and mails nothing (changed on 2026-12-26, see "Email"). Collecting them means asking GitHub and Discord for the email scope: a product and privacy decision that is not taken here.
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
- The original brief (PROMPT.md) and the plans of stages 1 to 11 were removed once done: the brief lives on in `docs/design.md` and CLAUDE.md, all of them in the history up to v0.1.0.
- Brand: `brand/` is generated by `web/dev/brand.ts` from the site's own drawings. The mark replaces the temporary one of stage 6.
- SEO: only public projects, types of search and written pages are indexed; every other page says `noindex` (`Head.svelte`).

- `platform/service` (not in the plan's file table) holds the serve/migrate lifecycle shared by all services.
- `outbox.next_attempt_at` is a column beyond the design: it stops a rejected row from starving the others.
- k3s deploy verified in the cloud sandbox, not on a VPS. `deploy.sh` rollback tested there for a failing `/readyz` and a failing smoke test: old version kept serving (no 5xx).
- `golang.org/x/net` raised to 0.64.0 (GO-2026-7051).

## Last commit

see `git log` of `main`.

## Not verified

- On a VPS: `install.sh` with k3s under systemd, deploy over SSH, the provider's firewall, and NetworkPolicy blocking (the sandbox kernel cannot enforce it).
- With real accounts: sign-in with GitHub, Discord, Google, GitLab, Microsoft, Modrinth and Steam, copying a project from Modrinth, Cloudflare in front, R2 (signed uploads, browser CORS, backups), Infisical.
- The deploy workflow on GitHub (it needs a VPS). CI passes there and publishes the 12 images, signed.
- The real-restore runbook with `DB_HOST` (the drill into a throwaway cluster is verified).
- Load on writes and on pages of the web server, load through Kubernetes and mTLS, and search and reads under each other's load at full size.
- Safari, Firefox, real phones and field INP; screen readers by ear; uploads near 250 MiB through a browser.
- Detection of real malware beyond EICAR and the test samples; freshclam updates over time.
- Novu sending real email; the visitor salt's expiry across a real midnight; certificate renewal after 60 days.

- On the real Dokploy: sign-in, an upload from start to download, a virus scan, R2. The site, the certificates, Cloudflare in front and the engines over HTTPS do work there.
- The `latest` tags: CI makes them on the first push to `main` after stage 11.

## Security audit of user data, 2026-12-27

Read: every endpoint, the calls between services, the web server, logs, erasure and the production stacks. Checked from outside, without signing in: what the domains of production answer.

- Fixed: traces carried the visitor's address and browser to whoever receives them (`platform/httpx`).
- Fixed: pictures were published with their metadata, such as where a photo was taken. Now only what makes the picture is kept (`services/file/image.go`). Pictures uploaded before stay as they are.
- Fixed: some answers for one account, such as revenue, did not say `no-store` (`platform/auth`).
- Fixed since: people see where they are signed in, and can end one session or all others (`services/identity/device.go`).
- Open: see "Pictures of drafts" and "Visitor addresses" below.

## Known gaps

- WebTransport works per replica of notification: the ticket and the certificate are kept in memory. On k3s there is server-sent events only, since no UDP port is set up there.
- News are missed while notification has lost its connection to PostgreSQL; pages that come back read everything anew.
- After a project is deleted its comments and follows stay in community's database, where nothing reaches them.
- Whether an address is free at Modrinth is asked when the project is made; somebody can take it there later.
- Nobody is notified of an invitation to an organization: it is on their dashboard and organizations page.

- Closing a day makes search reindex every project downloaded that day, embedding included, one at a time. That is minutes for thousands of projects and hours for 165,000; send only the changed count before growing that far.
- Query embedding limits search: 35 searches a second take about 4.7 of 8 cores (`deploy/load/README.md`).
- `complete` of a 250 MiB upload took 3.8 s through the gateway in the sandbox (limit 30 s), so it stays synchronous; a slower disk or store could differ.
- Alerts are shown in Grafana and Prometheus only: nothing sends them anywhere (no Alertmanager or contact point).
- Projects indexed before stage 10 with nothing published stay in search until `search reindex`.
- The web server exports no metrics, so error rate and latency cover the Go services only.
- CI scans with Trivy and fails on a fixable HIGH or CRITICAL finding, so a new advisory in a base image can turn `main` red.
- GSAP is not open source: a lawyer must review shipping it with AGPL-3.0 code (`THIRD_PARTY_LICENSES.md`).
- The gateway does not compress HTML; Cloudflare will have to.
- Too many sign-in attempts still answer with the API's JSON.
- The download page picks from the newest 500 versions of a project, since the API cannot filter versions.
- Meaning search has no relevance cut-off: a query that matches nothing still returns the nearest projects.
- Download counts rise when a day closes, so the pages are up to a day and six hours behind.
- Invitations are not checked for an existing account through the API (the web looks the name up), and an invitee is not notified: they see it on their dashboard.
- Downloaders are remembered by account from stage 7 on and only when signed in; earlier or anonymous ones cannot be warned.
- Deleted accounts' ids remain in outbox rows, NATS streams (until their retention ends) and audit logs.
- `/v1/me/export` does not include follows, comments, notifications or preferences.
- A sole owner who deletes their account leaves the project without members.
- The dates of the season Lunar move every year; an administrator changes them at `/admin/seasons`. The default is that of 2027.
- The mascot is a set of pictures made from 3D models that are not in the repository (`web/dev/mascot.ts`).
- Only the cape of ModKitsu can be worn (`capePixels` in `services/identity/skins.go`). Capes uploaded before stay until their owner deletes them.
- Skins cannot be reported through moderation; staff cannot remove one.
- Sessions from before v0.5.4 show as "Unknown device" until they end. Nobody is told by email about a new sign-in.
- Pictures of drafts and hidden projects are in the public bucket for good, at an address nobody can guess.
- Visitor addresses: production uses `X-Real-IP` behind Cloudflare's proxy, so visitors may share one rate limit (`deploy/docker/README.md`).
- Staff cannot suspend or close an account: identity has no route or command for it.
- A creator cannot withdraw a published version: the status `withdrawn` exists, but nothing sets it.
- No SDK is generated from `api/`, and there is no staging namespace (both named in the design).
- Withdrawals are sent by hand. Before a payment method is switched on, the open points of the rewards terms need a lawyer, and somebody has to be able to send the money.
- An administrator can record the payment of their own withdrawal; the audit log shows it.
- Offline names are only kept apart within ModKitsu: one can be the name of a Microsoft account at Mojang. Nobody chooses theirs, and it stays when the user name changes; only raising `epoch` with a new name in the database changes it.
- Somebody who sets the clock of their computer back to within a lease prolongs it, until they sync again.
- A settlement that is reversed after its money was withdrawn leaves a balance below zero, which later months fill up.


## Blockers (need the user)

- Launcher: Mojang has granted the Minecraft API (told by the owner on 2026-12-29; a sign-in with a licensed account has not been tried here yet). Still needed: make the key for updates (`launcher/README.md`, "Releasing it").
- CurseForge: `CURSEFORGE_API_KEY` in the environment of the app stack (`deploy/docker/env.sh` says where from). CurseForge announced that downloads will need a key too; the launcher has none, so they would then fail.
- VPS: run `deploy/cluster/install.sh`; set repo secrets `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`, `VPS_KNOWN_HOSTS`. The SSH user needs helm, kubectl and read access to the k3s kubeconfig.
- Infisical: fill the values of `deploy/.env.example`; `deploy/cluster/secrets.sh` makes the Secrets.
- Domain and Cloudflare origin certificate before Envoy is made public.
- An app at each sign-in provider that is wanted (`docs/deploy-k3s.md`, step 4).
- Cloudflare R2 buckets and keys for files and backups.
- The exact steps are in `docs/deploy-k3s.md`, "Production checklist".

## Task 6 notes

- Verified on real k3s v1.37.4 in the cloud sandbox (`scripts/sbx-k3s.sh`), not on a VPS.
- **Not verified: NetworkPolicy blocking.** The sandbox kernel cannot enforce it (no `xt_physdev`). Test on the VPS: a pod without the service labels must not reach `http://ping/healthz`.
- Envoy is a ClusterIP service until the domain and Cloudflare certificate exist.
