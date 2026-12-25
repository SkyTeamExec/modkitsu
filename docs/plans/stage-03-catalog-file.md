# Stage 3: catalog and file

Goal: creators create projects, teams and draft versions and upload files that land in quarantine
and cannot be downloaded. Spec: docs/design.md "Fitur, peran", "Desain database" (catalog), "API dan event", "File, scan".

Allowed new dependency: github.com/minio/minio-go/v7 (S3 API: R2 in production, a local S3 server in dev/tests).

## services/catalog
Schema from the design plus: version_files.verdict (pending|clean|suspicious|malicious).
Routes: POST /v1/projects (Idempotency-Key), GET /v1/projects/{slug}, PATCH /v1/projects/{id}, GET /v1/projects (cursor, public only),
GET/PUT/DELETE /v1/projects/{id}/members (owner; share_bps of a project always totals 10000; last owner cannot leave),
GET/POST /v1/projects/{id}/versions, POST /v1/versions/{id}/submit, GET /v1/versions/{id}/download (published only, redirect to
PUBLIC_FILES_URL/<sha512>), POST /v1/files/lookup (bounded batch), GET /v1/me/projects, PNG/JPEG/WebP icon and gallery upload references.
Versions carry channel, side client|server|both, game versions, loaders, dependencies, changelog. Published files are immutable.
Hidden and draft projects are invisible to non-members. Unlisted is reachable by link only.
Events: consume file.upload.completed.v1; publish catalog.project.changed.v1, catalog.project.hidden.v1, catalog.version.published.v1,
catalog.review.requested.v1 (addition to the design: catalog knows whether a creator is new, scan does not).
gRPC for file: may this user upload to this version?
Markdown is stored raw and sanitized at render time (web, stage 6).

## services/file
Tables uploads, blobs(sha512 pk). POST /v1/versions/{id}/uploads (uploader+, declared size <= MAX_UPLOAD_BYTES, default 250 MiB,
presigned PUT into the quarantine bucket), POST /v1/uploads/{id}/complete (verify size, stream SHA-512, refuse blocked hashes,
publish file.upload.completed.v1). Consume catalog.version.published.v1 (copy quarantine -> public bucket, object name = sha512)
and catalog.project.hidden.v1 (remove public objects no other visible version uses). The quarantine bucket has no public access.
Modpack manifest format "modkitsu.modpack.v1" documented in docs/modpack-format.md (path, sha512, size, side).

## Tests
Role matrix for every write route (guest, stranger, viewer, uploader, maintainer, owner, moderator, admin), share totals,
idempotency, pagination, path/filename validation, oversize and wrong-size upload, quarantined file not downloadable.
Each service: OpenAPI routes, chart values, compose entry, CI image.
