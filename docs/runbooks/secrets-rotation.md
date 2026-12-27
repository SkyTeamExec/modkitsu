# Rotate secrets

Change the value in Infisical first, then the cluster Secret (run `secrets.sh` again,
[Secrets](../deploy-k3s.md#secrets)), then restart who reads it. Or patch one key:

    kubectl -n modkitsu patch secret catalog-env --type=merge \
      -p "{\"stringData\":{\"KEY\":\"$NEW\"}}"
    kubectl -n modkitsu rollout restart deployment/catalog

| Secret | Keys | Restart, and notes |
| --- | --- | --- |
| `pg-<service>-app`, `pg-<service>` | `password` | CloudNativePG sets the role's password (the Secret's `cnpg.io/reload` label); then run `secrets.sh` ([Secrets](../deploy-k3s.md#secrets)), which rewrites `DATABASE_URL`, and restart. Open connections stay, new ones fail until then. |
| `identity-env` | OAuth client secrets | identity |
| `identity-env` | `IDENTITY_KEY` | Do not rotate casually: it encrypts two-factor keys. After a leak: new key, then `kubectl -n modkitsu exec deploy/identity -- /app reset-mfa <username>` for each enrolled person. |
| `identity-env` | `OFFLINE_LEASE_KEY` | identity. Launchers know only its public half, so nobody plays offline until they have one built with the new key ([launcher](../../launcher/README.md#playing-offline)). |
| `analytics-env`, `web-env` | `INGEST_TOKEN` | the same value in both; analytics, web |
| `analytics-env` | `CLICKHOUSE_PASSWORD` | clickhouse, analytics |
| `search-env` | `MEILI_KEY` | meilisearch, search |
| `imgproxy-env`, `web-env` | `IMGPROXY_KEY`, `IMGPROXY_SALT` | imgproxy, web; old image URLs stop working |
| `file-env`, `scan-env` | `S3_ACCESS_KEY`, `S3_SECRET_KEY` | new R2 key first, revoke the old after the restart |
| `backup-s3` | `ACCESS_KEY_ID`, `ACCESS_SECRET_KEY` | then `kubectl -n modkitsu get cluster pg` must keep `ContinuousArchiving` |
| repository secrets | `VPS_SSH_KEY` | `gh secret set VPS_SSH_KEY < key`; remove the old public key on the server |

## Certificates between services

cert-manager renews them every 60 days and nothing needs a restart. To replace one now:

    kubectl -n modkitsu delete secret catalog-tls

After a leak of the CA key: delete `grpc-ca` and every `<service>-tls` Secret, then
`kubectl -n modkitsu rollout restart deployment` (calls fail while old and new mix).
