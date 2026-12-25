# Deploy a service

Needs: the image of the commit in GHCR (CI builds it on `main`), the Secrets
`<service>-env` and `<service>-migrate-env` (`deploy/cluster/secrets.sh`), and on first install
`deploy/cluster/install.sh`.

From GitHub:

    gh workflow run deploy.yml --ref main -f service=catalog -f sha=<40-hex-sha>

On the server, from a checkout of that commit:

    deploy/deploy.sh catalog <sha>

It migrates (as the owner), rolls out and smoke tests; on failure the previous release
keeps serving. Check the image signature first if in doubt:

    cosign verify ghcr.io/unknowuser0/modkitsu/catalog:<sha> \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      --certificate-identity https://github.com/UnknowUser0/modkitsu/.github/workflows/ci.yml@refs/heads/main

Watch:

    kubectl -n modkitsu get pods -l app.kubernetes.io/name=catalog
    kubectl -n modkitsu logs deploy/catalog --since=10m
    kubectl -n modkitsu port-forward svc/lgtm 3000   # dashboard "ModKitsu", Alerting

After changing `deploy/observability/`, run `install.sh` again, then
`kubectl -n modkitsu rollout restart deployment/lgtm`.
