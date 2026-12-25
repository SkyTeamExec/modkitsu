# A malicious file

A scan verdict of `malicious` blocks the hash and removes the public copy by itself, and
downloaders are told. Act by hand when a file passed the scan.

1. Hide the project now (web: the project's page, or with a moderator's session):
   `PATCH /v1/projects/<id>` with `{"visibility":"hidden"}`. Downloads stop and `file`
   removes the public copies. A CDN may still cache them: purge the file URL there.
2. Reject the version in `/moderation` (queue item opened by a report:
   `POST /v1/reports`).
3. Add a YARA rule to `services/scan/rules/modkitsu.yar`, release `scan`, then judge every
   stored file again:

       kubectl -n modkitsu exec deploy/scan -- /app rescan

4. Check what is blocked:

       kubectl -n modkitsu exec -it pg-1 -c postgres -- psql -d scan -c \
         "SELECT sha512, verdict FROM hash_verdicts WHERE verdict = 'malicious'"

A false positive (fix the rule first):

    kubectl -n modkitsu exec deploy/scan -- /app unblock <sha512> "reason"
    kubectl -n modkitsu exec deploy/scan -- /app rescan

Never download the sample to your own machine. It stays in the quarantine bucket.
