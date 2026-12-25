# Stage 4: scan and moderation

Goal: the EICAR file is rejected and a clean file is published. Spec: docs/design.md "File, scan, dan moderasi", "Keamanan".

## services/scan (worker)
Consumes file.upload.completed.v1; tables scans, scan_findings, hash_verdicts; publishes scan.completed.v1.
Steps: blocked-hash lookup; real file type (jar/zip/mrpack by magic, not extension); archive checks (path traversal, absolute paths,
symlinks, entry count, total uncompressed size, compression ratio, nesting depth) without ever extracting to disk paths from the archive;
clamd INSTREAM over TCP (stdlib); YARA rules (yara CLI in the scan image, rules in services/scan/rules); static class-file
constant-pool analysis (process execution, dynamic class loading/download-and-run, session/token theft, webhooks, heavy obfuscation);
modpack manifests may not embed foreign jars. Verdict clean | suspicious | malicious. Malicious blocks the hash.
Scanner error or timeout: no verdict, file stays quarantined, event is redelivered then dead-lettered.
Files over the ClamAV limit are rejected, never skipped. JARs are never executed.
Deployment: no internet egress, non-root, read-only root filesystem. `scan rescan` re-queues published files.

## services/moderation
Tables reports, review_items, decisions, appeals, audit_log (append only).
Consumes scan.completed.v1 and catalog.review.requested.v1; publishes moderation.decision.made.v1.
Routes: GET /v1/moderation/queue (with scan findings and diff against the previous version's file list), POST
/v1/moderation/items/{id}/decision (approve|reject|hide, reason required), POST /v1/reports, GET /v1/moderation/reports,
POST /v1/moderation/decisions/{id}/appeal (project member), POST /v1/moderation/appeals/{id}/decision.
A moderator never decides an appeal of their own decision. The first three versions of a new creator are always reviewed.
A published file later found malicious stops downloading.

## Tests
EICAR rejected, zip bomb, traversal, crafted class files per rule, clean file published after review rules, scanner down,
appeal self-decision refused, cross-project access, end to end upload -> scan -> review -> publish -> download with real
ClamAV in compose.
