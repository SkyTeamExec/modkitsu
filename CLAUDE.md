# ModKitsu

Open source platform for Minecraft: Java Edition content. License AGPL-3.0.

- Product/architecture source of truth: [docs/design.md](docs/design.md)
- Current plan: [docs/plans/](docs/plans/) · Status and decisions: [docs/PROGRESS.md](docs/PROGRESS.md)
- Original brief (process rules in "BAGIAN A"): [PROMPT.md](PROMPT.md)
- Talk to the user in Indonesian. Code, commits, API, repo docs and web UI are English.

## Commands

    go build ./... && go vet ./...          # local
    scripts/sbx.sh 'go test -race ./...'    # tests need Docker: run in the cloud sandbox

## Layout

    platform/   shared packages (config, httpx, db, event, telemetry, testkit)
    services/   one directory per service, copied from services/ping
    deploy/     compose, Helm chart, cluster manifests
    web/        SvelteKit frontend (Bun)

## Code rules

- Ask in order: needed? already in repo? stdlib? installed dependency? Only then add code or a dependency.
- Never drop validation, authorization checks, error handling, accessibility or correctness for brevity.
- Comments explain why. Mark limited shortcuts with `ponytail:` (limit + upgrade path).
- A service never reads another service's database.
- No secrets in the repo. No fake stats, reviews or users on public pages.
- Write the failing test first; never weaken a test to make it pass.
- Ask the user before: push, GitHub repo/PR, VPS/DNS/cluster changes, paid actions, deleting data.
