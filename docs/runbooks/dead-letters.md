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
rows are sent again by themselves. Until then analytics days stay open and search lags.

Scan queue (`ScanQueueBacklog`): `kubectl -n modkitsu logs deploy/scan` and ClamAV's.
Files whose attempts ran out: `kubectl -n modkitsu exec deploy/scan -- /app rescan`.
