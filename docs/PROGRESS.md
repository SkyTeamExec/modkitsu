# Progress

| Stage | Branch | Status |
| --- | --- | --- |
| 1. Foundation | stage-01-foundation | code done; CI unverified on GitHub |
| 2. Identity | stage-02-identity | done in the sandbox; real OAuth apps and R2 untested |
| 3. Catalog and file | stage-03-catalog-file | done in the sandbox (compose); not deployed to k3s, R2 untested |
| 4. Scan and moderation | | todo |
| 5. Search | | todo |
| 6. Web | | todo |
| 7. Community and notification | | todo |
| 8. Analytics and revenue | | todo |
| 9. Landing page | | todo |
| 10. Hardening | | todo |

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

## Decisions

- Stage 3: projects cannot leave `draft` until a version is published, so nothing is public unreviewed.
- Stage 3: moderators and admins (with two-factor) can read drafts and hidden projects, and hide or restore them (audited).
- Stage 3: `file.image.uploaded.v1` is an addition: images are type-checked and go straight to `img/<sha512>` in the public bucket, without scan or review.
- Stage 3: the dev and test object store is RustFS 1.1.0; R2 in production.

- Stage 2: per-IP and per-account limits live in the services (Redis), not in the gateway.
- Stage 2: gRPC is plaintext behind NetworkPolicy until mTLS in stage 10.
- Stage 2: backups use the CloudNativePG Barman Cloud plugin v0.16.0 with cert-manager v1.22.0; `deploy/backup/enable.sh` turns them on.
- Stage 2: verified in the sandbox: compose fake login and `/v1/me`, identity on k3s (`deploy.sh` smoke), `restore-test.sh` with PITR against RustFS 1.1.0.

- Tests run in a Docker cloud sandbox (`scripts/sbx.sh`); the Windows host has no Docker.
- PROMPT.md was recovered byte-for-byte from the chat paste, then split with the awk commands in it.

- `platform/service` (not in the plan's file table) holds the serve/migrate lifecycle shared by all services.
- `outbox.next_attempt_at` is a column beyond the design: it stops a rejected row from starving the others.
- k3s deploy verified in the cloud sandbox, not on a VPS. `deploy.sh` rollback tested there for a failing `/readyz` and a failing smoke test: old version kept serving (no 5xx).
- `golang.org/x/net` raised to 0.64.0 (GO-2026-7051).

## Last commit

`feat(deploy): run catalog and file locally and in the chart` (branch stage-03-catalog-file, not pushed).

## Not verified

- Stage 3: R2 (signed `Content-Length` on presigned PUT, copy headers), browser CORS, k3s deploy of catalog and file and their regex routes.

## Known gaps

- catalog does not yet consume `identity.user.deleted.v1`: a deleted account stays a project member.
- Members are added without consent or an existence check (needs invitations).

- Sign-in against real GitHub and Discord; backups against Cloudflare R2; outbound HTTPS under an enforced NetworkPolicy.
- Backup failure alerting (stage 10).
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

## Deferred to stage 10 (from stage 2 security review)

- mTLS between services (gRPC is plaintext; NetworkPolicy restricts port 9090 meanwhile).
- Run `serve` as a non-owner database role so audit_log triggers cannot be dropped.
