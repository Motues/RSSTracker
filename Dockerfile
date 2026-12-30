# syntax=docker/dockerfile:1.7

# Build stage: the SQLite driver is pure Go, so CGO can stay disabled and the
# binary can be cross-compiled for every target platform on the build platform.
#
# The frontend is built by CI (or locally with `pnpm build`) before this image
# is built; both the container image and the native release archives reuse the
# same backend/dist output.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src

# Cache module downloads separately from the source.
COPY backend/go.mod backend/go.sum ./
# Optional: pass --build-arg GOPROXY=https://goproxy.cn,direct when the default
# Go module proxy is unreachable from the build network.
ARG GOPROXY
RUN if [ -n "${GOPROXY}" ]; then go env -w GOPROXY="${GOPROXY}"; fi \
 && go mod download

COPY backend/main.go ./
COPY backend/api ./api
COPY backend/config ./config
COPY backend/internal ./internal
COPY backend/utils ./utils
COPY backend/dist ./dist

# Fail early instead of shipping an image without the frontend.
RUN test -f dist/index.html || { \
      echo "error: backend/dist/index.html is missing." >&2; \
      echo "Build the frontend first: pnpm --dir frontend build" >&2; \
      exit 1; \
    }

ARG VERSION=dev
ARG COMMIT=unknown
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/rss-tracker .

# Runtime stage. ca-certificates and tzdata are needed for outbound HTTPS and
# for time zone handling.
FROM alpine:3.22

# hadolint ignore=DL3018
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S -g 10001 rss \
 && adduser -S -u 10001 -G rss rss \
 && mkdir -p /data /app/log \
 && chown -R rss:rss /data /app

ARG VERSION=dev
LABEL org.opencontainers.image.title="RSSTracker" \
      org.opencontainers.image.description="A personal, self-hosted RSS tracker in a single binary" \
      org.opencontainers.image.source="https://github.com/Motues/RSSTracker" \
      org.opencontainers.image.url="https://github.com/Motues/RSSTracker" \
      org.opencontainers.image.version="${VERSION}"

WORKDIR /app

COPY --from=build /out/rss-tracker /usr/local/bin/rss-tracker
COPY --from=build /src/dist /app/dist

# Do not rely on the host umask: the process runs as an unprivileged user and
# must be able to read the frontend files.
RUN chmod 0755 /usr/local/bin/rss-tracker \
 && chown -R rss:rss /app/dist \
 && chmod -R a+rX /app/dist

USER 10001:10001
VOLUME ["/data"]
EXPOSE 14080
STOPSIGNAL SIGTERM

ENV DB_PATH=/data/rss.db \
    STATIC_PATH=/app/dist

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["wget", "-q", "--spider", "http://127.0.0.1:14080/api/health"]

ENTRYPOINT ["/usr/local/bin/rss-tracker"]
