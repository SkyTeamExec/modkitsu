# Stage 2: identity

Goal: people can sign in with GitHub or Discord, keep a session, enable TOTP, create API tokens,
and other services can ask who the caller is. Done when cross-role access tests pass and a
PostgreSQL backup has been restored successfully.

## Constraints
- All of docs/design.md "Keamanan" and "Hak akses" that concern identity.
- New dependencies allowed: github.com/redis/go-redis/v9, golang.org/x/oauth2, google.golang.org/grpc,
  google.golang.org/protobuf. TOTP and token hashing use the standard library. Pin latest stable.
- Redis 8 is cache/rate limit only; sessions of record live in PostgreSQL.

## Task A: services/identity (copy of services/ping)
Tables: users(id, username, display_name, avatar_url, role user|creator|moderator|admin, created_at, deleted_at),
oauth_accounts(provider, provider_user_id, user_id), sessions(token_hash, user_id, csrf_token, mfa_passed, expires_at),
mfa_credentials(user_id, totp_secret encrypted with AES-GCM key from env, confirmed_at, last_used_step),
api_tokens(id, user_id, name, token_hash, scopes, expires_at, last_used_at), audit_log (append only, enforced by trigger), outbox, processed_events.
HTTP: GET /v1/auth/{github|discord}/start and /callback (PKCE, state bound to a cookie, redirect target allow-listed),
POST /v1/auth/logout, GET /v1/me, GET /v1/me/export, DELETE /v1/me (event identity.user.deleted.v1),
POST /v1/me/mfa/totp, POST /v1/me/mfa/totp/confirm, POST /v1/auth/mfa, DELETE /v1/me/mfa/totp,
GET/POST/DELETE /v1/me/tokens, PUT /v1/users/{id}/role (admin with MFA, audited).
Cookie HttpOnly, Secure, SameSite=Lax. Unsafe methods with a cookie need the X-CSRF-Token header.
Moderator and admin privileges apply only after MFA; API tokens never carry them.
First admin: `identity grant-admin <username>`.
platform/ratelimit: Redis fixed window, per IP and per account/token; fail open and log if Redis is down
(the edge limit still applies). 429 problem+json with Retry-After.
platform/auth: gRPC contract api/proto/identity/v1 Introspect(session|token) -> user_id, username, role, scopes, mfa;
server in identity, client + HTTP middleware (authentication, CSRF, rate limit) for other services.
api/openapi.yaml documents every route; a test fails when a registered route is missing.
deploy/dev/fakeoauth: tiny fake provider used by tests and local compose only; provider URLs are env-configurable.
Tests (integration, real Postgres and Redis): full login for both providers, state/PKCE tampering, open redirect,
CSRF, expired session, TOTP (RFC 6238 vectors, replay), token scope and expiry, every role against every protected route,
export and delete, rate limit, introspection.

## Task B: environment and backup
compose: redis, identity, fakeoauth, env example. Chart values for identity, gRPC port, NetworkPolicy, Redis in cluster,
second database. Daily backup plus WAL archiving to S3-compatible storage off the database volume (R2 in production,
a throwaway MinIO-compatible server in tests), and deploy/backup/restore-test.sh that restores into an empty
database and checks row counts and a point-in-time target. CI builds the new service.
