# Deploy on k3s

One server with k3s: rolling updates, continuous database backups and alert rules. For a plain
Docker or Dokploy server, use [deploy/docker](../deploy/docker/README.md) instead.

## Install

On the server, as root, from a checkout of this repository, with `curl`, `openssl` and
[Helm](https://helm.sh/docs/intro/install/) 4.3 installed:

    deploy/cluster/install.sh

It installs k3s, Envoy Gateway, CloudNativePG, cert-manager, NATS, Redis, ClamAV, the
search engines, ClickHouse, imgproxy and Grafana, and is safe to run again. Some pods
show `CreateContainerConfigError` until the next step creates their Secrets.

## Secrets

Keep the values of [deploy/.env.example](../deploy/.env.example) in Infisical and pipe them
into the script, which builds every `<service>-env` Secret without writing to disk:

    infisical export --env=prod --format=dotenv | deploy/cluster/secrets.sh

Every database has two roles: the owner, which only migrates (`<service>-migrate-env`),
and `<service>_app`, which serves and cannot change the schema or rewrite audit logs and
the ledger (`<service>-env`). The script reads both passwords from the Secrets
`install.sh` made; a service refuses to start with the owner's URL. Keep a copy of
`IDENTITY_KEY` in Infisical: the database backup is useless for two-factor without it.

After changing a value, run the script again and restart who reads it
([rotation](runbooks/secrets-rotation.md)).

The scan worker may only reach the database, NATS, ClamAV and, through a proxy, the
host of `S3_ENDPOINT`.

## First deploy

In this order, with the image tag CI pushed (the commit SHA):

    for s in identity catalog file scan moderation search community notification analytics revenue web; do
      deploy/deploy.sh "$s" <sha> || break
    done

Then register, enrol two-factor on the site, and make yourself the first administrator:

    kubectl -n modkitsu exec deploy/identity -- /app grant-admin <username>

`ping`, the template service, has a public write route; deploy it only to try the pipeline.

## Production checklist

The cluster has only been run in a sandbox: nothing below has been tried on a real server yet.

1. **VPS**: 8–12 vCPU, 32 GB RAM, 300 GB NVMe, a systemd Linux. In the provider's
   firewall allow 22 from you and 443 from [Cloudflare's ranges](https://www.cloudflare.com/ips/)
   only. k3s publishes services past host firewalls, so this must be the provider's.
   Never expose 6443.
2. **GHCR pull secret** (private packages): a GitHub token with only `read:packages`, in
   `/etc/rancher/k3s/registries.yaml` (mode 600), then `systemctl restart k3s`:

       configs:
         ghcr.io:
           auth: {username: <github-user>, password: <token>}

3. **R2**: buckets `modkitsu-quarantine`, `modkitsu-public` and one for backups. Give only
   the public one a custom domain (`PUBLIC_FILES_URL`). On the quarantine bucket add a
   lifecycle rule deleting `uploads/` and `staging/` after one day, and this CORS policy
   with your site:

       [{"AllowedOrigins": ["https://example.com"], "AllowedMethods": ["PUT"],
         "AllowedHeaders": ["content-type"], "MaxAgeSeconds": 3600}]

   API tokens: read and write on the two content buckets (`S3_ACCESS_KEY`), read only on
   quarantine (`SCAN_S3_ACCESS_KEY`), read and write on the backup bucket.
4. **Sign-in and email**: [sign-in.md](sign-in.md) shows where to get the ID and secret of each
   provider and a mail server. The values go to Infisical.
5. **Infisical**: a project with environment `prod` holding every variable of
   [deploy/.env.example](../deploy/.env.example); install the CLI on the server and
   `infisical login` with a read-only machine identity.
6. Run `install.sh`, `secrets.sh`, the backups below and the first deploy above.
7. **DNS and TLS** (Cloudflare): proxied `A` records for the site and the image domain to
   the server; SSL mode "Full (strict)". Create an origin certificate (SSL/TLS, Origin
   Server) covering them, then on the server:

       kubectl -n modkitsu create secret tls origin-tls --cert=origin.pem --key=origin.key
       # only if the image domain is in another zone, with that zone's certificate:
       kubectl -n modkitsu create secret tls origin-tls-images --cert=img.pem --key=img.key
       deploy/cluster/install.sh

   Envoy now listens publicly with TLS, and takes the visitor's address from
   `CF-Connecting-IP` (`deploy/cluster/gateway-public.yaml`). Do not cache `/v1/*` or
   signed-in pages in Cloudflare.
8. **GitHub**: repository secrets `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`, `VPS_KNOWN_HOSTS`
   for the deploy workflow; the SSH user needs helm, kubectl and the kubeconfig.
9. Check: `deploy/smoke/web.sh https://<site>`, sign in with each provider, upload a file,
   then `deploy/backup/restore-test.sh`.

## Backups

Daily base backup plus continuous WAL archiving (at most 5 minutes behind) to any
S3-compatible store outside the server, kept 30 days. Create the bucket, then:

    kubectl -n modkitsu create secret generic backup-s3 --from-env-file=/dev/stdin  # ACCESS_KEY_ID=…, ACCESS_SECRET_KEY=…
    BACKUP_BUCKET=<bucket> BACKUP_ENDPOINT=https://<account>.r2.cloudflarestorage.com deploy/backup/enable.sh

Every month run `deploy/backup/restore-test.sh`. It restores into a temporary empty
cluster `pg-restore` at a point in time, checks markers and row counts, and deletes it;
the server needs free disk for a second copy of the database. To try it without R2,
apply `deploy/backup/test-store.yaml` and use bucket `modkitsu-test` with endpoint
`http://test-store:9000`.

## Release a service

    helm upgrade --install ping deploy/chart -n modkitsu -f deploy/values/ping.yaml \
      --set image.tag=<sha> --rollback-on-failure --timeout 5m
    kubectl -n envoy-gateway-system port-forward \
      "$(kubectl -n envoy-gateway-system get svc -l gateway.envoyproxy.io/owning-gateway-name=modkitsu -o name)" 8080:80 &
    deploy/smoke/ping.sh http://127.0.0.1:8080

## Without a server

In the Docker cloud sandbox, `scripts/sbx-k3s.sh` starts a throwaway k3s; the header of
`deploy/e2e/cluster.sh` shows how to install everything on it and run the drills (upload
to download, rolling restart, bad release, restore, mTLS). The sandbox kernel cannot
enforce NetworkPolicy.


What to do when something goes wrong: [runbooks/](runbooks/).
