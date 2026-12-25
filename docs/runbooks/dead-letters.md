# Dead letters

Alerts: `DeadLetters` (also `ConsumerBacklog`, `OutboxStuck`). An event a service gave up
on after five attempts waits in the stream `DLQ`, subject `dlq.<subject>`, with the
header `Consumer`.

A shell with the NATS CLI:

    kubectl -n modkitsu run nats-box --rm -it --image=natsio/nats-box:0.19.2 --env=NATS_URL=nats://nats:4222 -- sh

In it:

    nats stream info DLQ
    nats stream get DLQ <sequence>          # subject, headers, payload

Find why it failed in the consumer's log (`kubectl -n modkitsu logs deploy/<consumer>`),
fix that, then replay. Consumers that already handled the event skip it (its id):

    nats stream get DLQ <sequence> --json > m.json
    subject=$(jq -r .subject m.json); jq -r .data m.json | base64 -d | nats pub "${subject#dlq.}" --force-stdin
    nats stream rmm DLQ <sequence> -f

Delete without replaying only when the event is truly obsolete (`rmm` alone).

`OutboxStuck` / `OutboxBacklog`: events have not reached NATS. Check NATS
(`kubectl -n modkitsu get pods -l app.kubernetes.io/name=nats`) and the service's log;
rows are sent again by themselves. Until then search lags.

## Downloads can be lost: watch the clock

Analytics closes a UTC day for good six hours after it ends (`CLOSE_AFTER`). It waits
only for downloads that are queued in NATS. It cannot see a download still unsent in
catalog's outbox (`outbox_pending{service_name="catalog"}`) or one in the `DLQ`
(`dlq.analytics.download.recorded.v1`): the day closes without them, and they are dropped
when they arrive. So fix the cause and drain both before that day closes (06:00 UTC for
yesterday). If that is not possible, stop analytics first:

    kubectl -n modkitsu scale deployment/analytics --replicas=0

Its statistics and view counting are off until you undo it, and do not deploy it
meanwhile. Then fix the cause, wait until catalog's `outbox_pending` is 0, replay the
dead-lettered downloads as above, and only then start it again:

    kubectl -n modkitsu scale deployment/analytics --replicas=2

The queued downloads are counted before the days close.

Scan queue (`ScanQueueBacklog`): `kubectl -n modkitsu logs deploy/scan` and ClamAV's.
Files whose attempts ran out: `kubectl -n modkitsu exec deploy/scan -- /app rescan`.
