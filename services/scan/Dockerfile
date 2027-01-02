# docker build -f services/scan/Dockerfile .
# The scanner needs the yara program, so it cannot use the distroless image of
# the other services.
FROM golang:1.27-alpine AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY platform platform
COPY services services
RUN --mount=type=cache,target=/root/.cache/go-build,sharing=locked CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/UnknowUser0/modkitsu/platform/service.Version=$VERSION" -o /out/app ./services/scan

FROM alpine:3.23
# The tag lags behind its own security updates.
RUN apk upgrade --no-cache && apk add --no-cache yara
COPY --from=build /out/app /app
COPY services/scan/rules /rules
ENV YARA_RULES=/rules/modkitsu.yar
USER 65532:65532
ENTRYPOINT ["/app"]
CMD ["serve"]
