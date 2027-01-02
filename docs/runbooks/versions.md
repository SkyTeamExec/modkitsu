# Versions

Every service, the web frontend, the relay, the agent and the relay link of a node have a version of their own, in
[`versions.json`](../../versions.json). It goes up when what goes into that build changed: its code, the shared code
and modules it imports, or its Dockerfile.

    go run ./tools/versions                  # after a change: raises the patch of what changed
    go run ./tools/versions -minor fleet,web # for a feature: raises the minor instead

Commit `versions.json` and `agent/update/version.go` with the change; CI fails a pull request that forgot. On `main`,
CI builds and publishes only the images whose version is not in the registry yet, tagged with that version and
`latest`. A service writes its version to its log when it starts. The relay shows it on the admin page, the agent on
the page of its node. The app and the launcher keep the version of the release.

If two pull requests changed the same service, merge `main` in and run the command again.
