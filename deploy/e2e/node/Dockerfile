# A throwaway machine with systemd to install the agent on; see services/fleet/node_e2e_test.go.
ARG BASE=debian:13
FROM ${BASE}
# docker.io or podman, to test those runtimes.
ARG EXTRA=
RUN apt-get update && apt-get install -y --no-install-recommends systemd systemd-sysv curl ca-certificates iproute2 procps socat ${EXTRA}
CMD ["/sbin/init"]
