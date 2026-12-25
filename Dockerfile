# docker build --build-arg SERVICE=ping .
FROM golang:1.27-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY platform platform
COPY services services
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./services/${SERVICE:?}

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/app /app
# Numeric, so Kubernetes can verify runAsNonRoot.
USER 65532:65532
ENTRYPOINT ["/app"]
CMD ["serve"]
