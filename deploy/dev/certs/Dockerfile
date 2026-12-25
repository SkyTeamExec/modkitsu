# Local compose only, never published or deployed. Build context: repository root.
FROM golang:1.27-alpine AS build
WORKDIR /src
# Only the standard library: no modules to download.
COPY go.mod ./
COPY platform/mtls/devca platform/mtls/devca
COPY deploy/dev/certs deploy/dev/certs
RUN CGO_ENABLED=0 go build -trimpath -o /out/app ./deploy/dev/certs

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
