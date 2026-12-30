# Roll back a service

    helm history catalog -n modkitsu
    helm rollback catalog <revision> -n modkitsu --wait --timeout 5m
    kubectl -n modkitsu rollout status deployment/catalog

Migrations are not rolled back; they must stay compatible with the release before.
If one is not, fix forward. Data damaged by a release: [restore.md](restore.md).
