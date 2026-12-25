# docker build web
FROM oven/bun:1.4.5-alpine AS build
WORKDIR /src
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile --ignore-scripts
COPY . .
RUN bun run build

# Only the binary comes from the Bun image: its distroless base lags behind
# Debian's security updates.
FROM gcr.io/distroless/cc-debian13:nonroot
COPY --from=oven/bun:1.4.5-distroless /usr/local/bin/bun /usr/local/bin/bun
WORKDIR /app
# Every dependency is bundled into the build.
COPY --from=build /src/build build
ENV PORT=8080 NODE_ENV=production ADDRESS_HEADER=x-forwarded-for
# Numeric, so Kubernetes can verify runAsNonRoot.
USER 65532:65532
ENTRYPOINT ["bun", "build/index.js"]
