# docker build --build-arg SERVICE=ping .
FROM golang:1.27-alpine AS build
ARG SERVICE
# From versions.json: what the relay and the services call themselves.
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY platform platform
COPY services services
COPY agent agent
COPY relay relay
# The images of all services share compiled packages. Locked: built side by side they
# would each compile everything, which an 8 GB machine does not survive.
RUN --mount=type=cache,target=/root/.cache/go-build,sharing=locked if [ "${SERVICE:?}" = relay ]; then from=./relay; else from=./services/$SERVICE; fi; \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$VERSION -X github.com/UnknowUser0/modkitsu/platform/service.Version=$VERSION" -o /out/app $from
# fleet hands out the agent that nodes install. Built word for word as agent/release/main.go does: it signed these bytes.
RUN --mount=type=cache,target=/root/.cache/go-build,sharing=locked mkdir /out/agent /out/data && \
    if [ "$SERVICE" = fleet ]; then for arch in amd64 arm64; do \
      GOTOOLCHAIN=go1.27.5 CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/agent/modkitsu-agent-linux-$arch ./agent || exit 1; \
    done; if [ -f agent/release.json ]; then cp agent/release.json /out/agent/; fi; fi

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/app /app
COPY --from=build /out/agent /agent
# Where the relay keeps its keys, on a volume.
COPY --from=build --chown=65532:65532 /out/data /data
# Numeric, so Kubernetes can verify runAsNonRoot.
USER 65532:65532
ENTRYPOINT ["/app"]
CMD ["serve"]
