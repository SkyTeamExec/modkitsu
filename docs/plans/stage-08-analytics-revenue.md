# Stage 8: analytics and revenue

Goal: ledger totals are zero and duplicate events are not counted. Spec: docs/design.md "Desain database" (revenue, analytics), "Bagi hasil".

services/analytics: consumes analytics.download.recorded.v1 (emitted by the catalog download route) and page views (POST /v1/views from the web
server), batches into ClickHouse download_events and view_events, visitor_hash with a daily salt, no raw IP, bot and burst filtering,
permanent daily rollups, dedup by event_id. Closes a day once: analytics.daily.closed.v1 with counts per project; catalog updates downloads.
GET /v1/projects/{id}/stats (team members).
services/revenue: share_rates (default 8000 bps, new rates only from a future period, admin with MFA), ledger (append only by trigger, deferred
constraint: every transaction sums to zero), settle period from a net amount entered by an admin and valid views, split by share_bps with
largest-remainder rounding so no micro is lost, reversal transactions, GET /v1/me/revenue. No ads yet: balance $0; payouts exist only as a
disabled switch that returns 409. No ad network integration.
Web: creator statistics and revenue pages, admin rate page. Property tests for rounding; duplicate and out-of-order events.
