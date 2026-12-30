# docker build --build-arg SERVICE=ping .
FROM golang:1.27-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY platform platform
COPY services services
COPY agent agent
# The images of all services share compiled packages. Locked: built side by side they
# would each compile everything, which an 8 GB machine does not survive.
RUN --mount=type=cache,target=/root/.cache/go-build,sharing=locked CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./services/${SERVICE:?}
# fleet hands out the agent that nodes install.
RUN --mount=type=cache,target=/root/.cache/go-build,sharing=locked mkdir /out/agent && \
    if [ "$SERVICE" = fleet ]; then for arch in amd64 arm64; do \
      CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o /out/agent/modkitsu-agent-linux-$arch ./agent || exit 1; \
    done; fi

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/app /app
COPY --from=build /out/agent /agent
# Numeric, so Kubernetes can verify runAsNonRoot.
USER 65532:65532
ENTRYPOINT ["/app"]
CMD ["serve"]
