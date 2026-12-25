# Stage 10: hardening

Goal: every target in docs/design.md "Testing", "Keamanan", "Backup dan alert" is met or listed as untested with its command.

mTLS between services (cert-manager), services run as non-owner database roles, k6 with 1 million projects and 100 million events
(search p95 < 300 ms, reads p95 < 200 ms), restore and rollback drills, security suite (EICAR, zip bomb, traversal, cross-project), Trivy, SBOM and
cosign in CI, Grafana dashboards and alerts (error rate, p95, scan queue, dead letters, disk, backups), full-stack k3s deploy, MIT licence for api/,
runbooks and final README.
