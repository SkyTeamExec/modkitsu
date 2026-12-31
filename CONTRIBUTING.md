# Contributing

Thank you for helping. Small, complete changes are the easiest to accept. For anything larger than a
fix, open an issue first, so that nobody writes something that does not fit.

## Set up

The website needs only [Bun](https://bun.sh): `cd web && bun install && bun run dev` runs it with sample
data. The services need Go 1.27 and Docker. [docs/development.md](docs/development.md) has the rest.

## Before you open a pull request

```sh
go build ./... && go vet ./... && go test -race ./...          # services
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run
cd web && bun run check && bun run lint && bun run test        # website
```

- Write the test first, and see it fail. Never weaken a test to make it pass.
- Look for what is already there: in the repository, in the standard library, in a package we have.
  A new dependency needs a reason.
- Keep validation, permission checks, error handling and accessibility, also when it makes the change longer.
- Comments say why, not what. Mark a shortcut with `shortcut:`, its limit and what to do then.
- After changing `api/openapi.yaml`, run `bun run api` in `web/`. After changing the fox, the hills or
  the logo, run `bun run brand`.
- A service never reads the database of another one.
- No secrets, no invented numbers, reviews or people on public pages.

Commits follow [Conventional Commits](https://www.conventionalcommits.org): `fix: the gateway looks up
IPv4 only`. Pull requests are squashed into one commit with the title of the pull request.

## Your rights

You keep the copyright of what you write and offer it under the license of the files you change:
[AGPL-3.0](LICENSE), or [MIT](api/LICENSE) in `api/`. The logo and the mascot are not open to forks;
see [brand/](brand/README.md).

Everybody here follows the [code of conduct](CODE_OF_CONDUCT.md). Security problems go through
[SECURITY.md](SECURITY.md), never through an issue.
