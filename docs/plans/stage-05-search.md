# Stage 5: search

Goal: keyword and meaning search that keeps working when Qdrant is down. Spec: docs/design.md "Pencarian", "API dan event".

services/search has no source data of its own (only outbox/processed_events and an index cursor). It consumes
catalog.version.published.v1, catalog.project.changed.v1 and catalog.project.hidden.v1, reads the current project over catalog gRPC
(so event order never matters), and writes Meilisearch and Qdrant.
- GET /v1/search: q, type, game_version, loader, side, sort (relevance|downloads|updated), cursor/limit. Only public projects.
- GET /v1/projects/{id}/similar.
- Both engines are queried in parallel, same filters, merged with Reciprocal Rank Fusion (k=60). No Qdrant (or embedding) answer in
  150 ms: Meilisearch result alone. Meilisearch down: 503 problem+json.
- Embeddings: multilingual-e5-small (384 dims, "query: "/"passage: " prefixes) served on CPU by a pinned container.
- `search reindex`: builds new indexes from catalog, then swaps aliases, so search never goes down.
- Plain net/http clients for the three engines; no SDK dependencies.
Tests: real Meilisearch and Qdrant (testcontainers), a deterministic fake embedder; Qdrant stopped and Qdrant slow;
hidden/draft/unlisted never returned; typo; filters in both engines; reindex during queries; stale event.
Compose, chart values, OpenAPI, CI, README.
