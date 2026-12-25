# docker build web
FROM oven/bun:1.4.5-alpine AS build
WORKDIR /src
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile --ignore-scripts
COPY . .
RUN bun run build

FROM oven/bun:1.4.5-distroless
WORKDIR /app
# Every dependency is bundled into the build.
COPY --from=build /src/build build
ENV PORT=8080 NODE_ENV=production ADDRESS_HEADER=x-forwarded-for
# Numeric, so Kubernetes can verify runAsNonRoot.
USER 65532:65532
ENTRYPOINT ["bun", "build/index.js"]
