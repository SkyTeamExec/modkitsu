# Progress

| Stage | Branch | Status |
| --- | --- | --- |
| 1. Foundation | stage-01-foundation | in progress |
| 2. Identity | | todo |
| 3. Catalog and file | | todo |
| 4. Scan and moderation | | todo |
| 5. Search | | todo |
| 6. Web | | todo |
| 7. Community and notification | | todo |
| 8. Analytics and revenue | | todo |
| 9. Landing page | | todo |
| 10. Hardening | | todo |

## Stage 1 tasks

- [ ] 1 config and HTTP server
- [ ] 2 database and migrations
- [ ] 3 outbox, relay, consumer
- [ ] 4 telemetry
- [ ] 5 ping service and local environment
- [ ] 6 k3s and Envoy Gateway
- [ ] 7 CI and deploy

## Decisions

- Tests run in a Docker cloud sandbox (`scripts/sbx.sh`); the Windows host has no Docker.
- PROMPT.md was recovered byte-for-byte from the chat paste, then split with the awk commands in it.

## Blockers

- None yet.

## Task 6 notes

- Verified on real k3s v1.37.4 in the cloud sandbox (`scripts/sbx-k3s.sh`), not on a VPS.
- **Not verified: NetworkPolicy blocking.** The sandbox kernel cannot enforce it. Test on the VPS: a pod without the service labels must not reach `http://ping/healthz`.
- Envoy is a ClusterIP service until the domain and Cloudflare certificate exist.
