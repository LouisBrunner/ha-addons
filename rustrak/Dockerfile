# syntax=docker/dockerfile:1

FROM scratch AS common
#checkov:skip=CKV_DOCKER_4: same behavior as COPY + extraction
ADD --unpack http://localhost:8787/common.tar.gz /

FROM rustrak/rustrak-server:v0.19.1@sha256:1117c4b627f350278ae5fcbb4b23d3f5397156bc2f4b9a103fc8f4daa1036a83 AS rustrak

FROM ghcr.io/home-assistant/base:3.23 AS builder
RUN apk add --no-cache curl~8.22.0
ARG OAUTH2_PROXY_VERSION=v7.15.3
ARG TARGETARCH

RUN --mount=from=common,source=_scripts/setup-oauth2-proxy.sh,target=/setup-oauth2-proxy.sh \
  sh /setup-oauth2-proxy.sh "${TARGETARCH}" "${OAUTH2_PROXY_VERSION}"

FROM ghcr.io/home-assistant/base:3.23
RUN apk add --no-cache caddy~2.11.4 openssl~3.5.9 jq~1.8.2 util-linux-misc~2.41
COPY --from=rustrak /app/rustrak /usr/bin/rustrak
COPY --from=rustrak /app/static /usr/share/rustrak
COPY --from=rustrak /lib/ /opt/glibc/
COPY --from=builder /usr/bin/oauth2-proxy /usr/bin/oauth2-proxy
COPY --from=common /base /
COPY --from=common /caddy /
COPY --from=common /oauth2-proxy /
COPY rootfs /

ARG BUILD_VERSION
LABEL \
  maintainer="Louis Brunner <opensource@e.lbrunner.net>" \
  org.opencontainers.image.authors="Louis Brunner <opensource@e.lbrunner.net>" \
  org.opencontainers.image.vendor="Louis Brunner's Home Assistant Apps" \
  org.opencontainers.image.licenses="MPL-2.0" \
  org.opencontainers.image.source="https://github.com/LouisBrunner/ha-addons" \
  org.opencontainers.image.url="https://github.com/LouisBrunner/ha-addons" \
  org.opencontainers.image.documentation="https://github.com/LouisBrunner/ha-addons/blob/main/rustrak/README.md" \
  org.opencontainers.image.version="${BUILD_VERSION}"

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s \
  CMD /bin/caddy-healthcheck.sh
