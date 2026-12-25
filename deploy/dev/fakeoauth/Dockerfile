# Local compose only, never published or deployed. Build context: repository root.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY deploy/dev/fakeoauth deploy/dev/fakeoauth
RUN CGO_ENABLED=0 go build -trimpath -o /out/app ./deploy/dev/fakeoauth

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/app /app
USER 65532:65532
ENTRYPOINT ["/app"]
