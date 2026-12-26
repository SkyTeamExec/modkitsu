# Stage 15: projects are reviewed, not versions; delete, download dialog, live news

Asked for by the user on 2026-12-26: moderation that is easy to understand and reviews projects instead of
versions, test downloads that do not count, a download dialog, addresses that do not clash with Modrinth,
an ID to copy, deleting a project, and news in real time over WebTransport.

## Decisions

- **A project is reviewed once.** Whether it was approved is derived: it is a copy from Modrinth, or a version
  of it was published. Approving publishes its scanned versions and makes a draft public. After that a version is published by its scan, and
  only what the scan finds suspicious waits for a person. This replaces "the first three versions of a creator".
- **It needs one version to test**: the first submitted version that has been scanned puts the project in the
  queue. The newest one is the version to test; the others that wait are listed with their findings.
- **Three answers**: approve, ask for changes (the versions become drafts again and the team sends them
  again; no appeal, since it is not final) and block (hides the project; can be appealed).
- **Copies from Modrinth** are approved from the start: the caller owns the project there.
- **The review request says `approved`**. Absent means no, so an older event can never skip the review.
- **Test downloads** come from quarantine through the file service (`GET /v1/versions/{id}/test-download`), for
  moderators, by a link that lasts a minute. They never reach the counter. The ordinary download counts only
  for a public or unlisted project.
- **Addresses**: a slug that a project at Modrinth uses is refused, except when copying that project. When
  Modrinth does not answer, nothing is created: a clash could not be undone later.
- **Deleting** is for owners. The row stays without its text, pictures, team invitations and address, because
  earnings that are not settled, dependencies and warnings about malicious files refer to it. The files leave
  the public bucket. The address is free again. A blocked project cannot be deleted.
- **Live news** say only that something changed; the page then reads it as always, with its own permissions.
  The notification service serves them: WebTransport on its own UDP port (`LIVE_ADDR`, `LIVE_URL`), as Traefik
  and Envoy pass on none, with a certificate that the browser accepts by its hash; and server-sent events
  through the gateway for every browser and network without it, and while no UDP port is open.

## Tasks

- [x] A catalog: slug check, delete, `approved`, counting
- [x] B file: test download
- [x] C moderation: project items, counts, migration of what waits
- [x] D web: ID, delete, download dialog, dashboard texts, new moderation pages
- [x] E notification: live hub, WebTransport, server-sent events; web client
- [x] F tests in a browser, docs, changelog
