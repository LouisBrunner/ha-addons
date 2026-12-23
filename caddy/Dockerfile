# syntax=docker/dockerfile:1

FROM caddy:2.11.9-builder-alpine AS builder
RUN xcaddy build \
  --with github.com/caddy-dns/cloudflare@v0.2.4 \
  --with github.com/mholt/caddy-ratelimit@v0.1.0

FROM ghcr.io/home-assistant/base:3.24-2026.11.1
RUN apk add --no-cache jq~1.8.2
COPY --from=builder /usr/bin/caddy /usr/bin/caddy
COPY rootfs /
ENV XDG_DATA_HOME=/data

ARG BUILD_VERSION
LABEL \
  maintainer="Louis Brunner <opensource@e.lbrunner.net>" \
  org.opencontainers.image.authors="Louis Brunner <opensource@e.lbrunner.net>" \
  org.opencontainers.image.vendor="Louis Brunner's Home Assistant Apps" \
  org.opencontainers.image.licenses="MPL-2.0" \
  org.opencontainers.image.source="https://github.com/LouisBrunner/ha-addons" \
  org.opencontainers.image.url="https://github.com/LouisBrunner/ha-addons" \
  org.opencontainers.image.documentation="https://github.com/LouisBrunner/ha-addons/blob/main/caddy/README.md" \
  org.opencontainers.image.version="${BUILD_VERSION}"

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s \
  CMD wget -q -O /dev/null "http://127.0.0.1:8080/healthz"
