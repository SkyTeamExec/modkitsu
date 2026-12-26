# Stage 11: new look, Docker Compose and Dokploy

Asked for by the user after trying stage 10 on a server: the site is uncomfortable to use, should clearly use GSAP and Motion and
look like Cloudflare's newest site, not its old dashboard; and there should be an install with Docker Compose and with Dokploy (raw).

- Web: new theme, navigation and landing page. Cloudflare's logo, illustrations and page layouts are not copied (docs/design.md).
- `deploy/docker`: a compose file per engine; every service, the web app and Envoy in one file. Envoy listens on port 80 without
  TLS, which Dokploy's Traefik adds. Every file works when pasted: no mounts from the repository.
- Security as on k3s: mTLS between services, database roles that do not own the schema, a scanner without internet.

Done when: all Playwright tests pass on the new look; `deploy/e2e/docker.sh` goes from upload to download through Traefik and Envoy;
`up.sh` starts the same stacks with plain Compose; the guide in `deploy/docker/README.md` covers both.
