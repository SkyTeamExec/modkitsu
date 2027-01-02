# ModKitsu

Open source platform for Minecraft: Java Edition content. License AGPL-3.0.

- Architecture: [docs/architecture.md](docs/architecture.md) · All documentation: [docs/README.md](docs/README.md)
- Design, plans, status and decisions are in `docs/internal/`, which only the maintainer has (ignored by git).
  Never put plans, known gaps or audits in the public documents.
- Logo and mascot: [brand/README.md](brand/README.md)
- Talk to the user in Indonesian. Code, commits, API, repo docs and web UI are English.

## Commands

    go build ./... && go vet ./...          # local
    scripts/sbx.sh 'go test -race ./...'    # tests need Docker: run in the cloud sandbox
    go run ./tools/versions                # after changing what a service is built from

## Layout

    platform/   shared packages (config, httpx, db, event, telemetry, testkit)
    services/   one directory per service, copied from services/ping
    agent/      runs on the machine of whoever adds a node
    relay/      carries players to servers that no port was opened for
    deploy/     compose, Helm chart, cluster manifests, smoke and end-to-end tests
    web/        SvelteKit frontend (Bun)
    launcher/   desktop launcher: Rust core, Tauri window, Svelte pages that share web/
    brand/      logo, mascot and pictures; made by `bun run brand` in web/, never by hand

## Code rules

- Ask in order: needed? already in repo? stdlib? installed dependency? Only then add code or a dependency.
- Never drop validation, authorization checks, error handling, accessibility or correctness for brevity.
- Comments explain why. Mark limited shortcuts with `ponytail:` (limit + upgrade path).
- A service never reads another service's database.
- No secrets in the repo. No fake stats, reviews or users on public pages.
- Write the failing test first; never weaken a test to make it pass.
- Never say something is done or safe without running it. Name what could not be tested.
- Only a person decides on legal exceptions. Do not copy logos, drawings or layouts of other brands.
- Credentials: name the variable and where to fill it in; never ask for the value or print it.
- Ask the user before: push, GitHub repo/PR, VPS/DNS/cluster changes, paid actions, deleting data.
