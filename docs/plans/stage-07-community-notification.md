# Stage 7: community and notification

Goal: a follower is told about a new version. Spec: docs/design.md "Fitur", "API dan event"; Novu in "Teknologi".

services/community: follows, comments (Markdown, soft delete, author/maintainer/moderator can remove, rate limited), PUT/DELETE
/v1/projects/{id}/follow, GET/POST /v1/projects/{id}/comments, DELETE /v1/comments/{id}, GET /v1/me/follows. Hidden/draft projects refuse both.
Publishes community.comment.created.v1. gRPC: followers of a project, paged.
services/notification: preferences (per kind: email, inbox), deliveries (idempotent per event+user+channel, retry), consumes version published,
decision made, comment created, malicious published file (tell signed-in downloaders), period settled. Sends through a Novu HTTP client
(stdlib). In-app inbox: GET /v1/me/notifications, POST /v1/me/notifications/read, so the site works when Novu is not configured.
All services consume identity.user.deleted.v1 and erase or anonymise what they hold (also closes the stage 3 gap); project invitations
need the member's consent.
Novu self-hosted: compose profile "novu" and cluster manifest with its own MongoDB and Redis (noeviction).
Web: follow button, comments, inbox, preferences. Playwright: follower receives the new version notice.
