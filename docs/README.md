# Documentation

## Run your own

| Way | For | Guide |
| --- | --- | --- |
| Docker Compose or Dokploy | one server, behind a proxy you already have | [deploy/docker](../deploy/docker/README.md) |
| k3s | rolling updates, continuous backups, alerts | [deploy-k3s.md](deploy-k3s.md) |

Both need an ID and a secret from at least one provider to sign in with, and a mail server if you want
email: [sign-in.md](sign-in.md) has the steps for each.

When something goes wrong, the runbooks have the steps:
[deploy](runbooks/deploy.md) · [roll back](runbooks/rollback.md) · [restore](runbooks/restore.md) ·
[a malicious file](runbooks/malicious-file.md) · [events that failed](runbooks/dead-letters.md) ·
[change secrets](runbooks/secrets-rotation.md) · [add or remove a relay](runbooks/relay.md) ·
[release the agent of nodes](runbooks/agent-release.md)

## Change it

- [development.md](development.md): run it, try each part, test, add a service
- [architecture.md](architecture.md): the services and how they talk
- [CONTRIBUTING.md](../CONTRIBUTING.md): the rules for a change
- [Load tests](../deploy/load/README.md): how fast it is, and how that was measured

## Build on it

- [api/openapi.yaml](../api/openapi.yaml): every public route
- [modpack-format.md](modpack-format.md): the manifest inside a modpack

## Behind the scenes

- [design.md](design.md): the full product design and its reasons, in Indonesian
- [PROGRESS.md](PROGRESS.md): what is done, decided and not yet verified
- [plans/](plans/): the latest plans
- [launcher/README.md](../launcher/README.md): the desktop launcher, and how to release it
