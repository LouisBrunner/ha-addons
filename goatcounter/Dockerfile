# syntax=docker/dockerfile:1

FROM scratch AS common
#checkov:skip=CKV_DOCKER_4: same behavior as COPY + extraction
ADD --unpack http://localhost:8787/common.tar.gz /

FROM ghcr.io/home-assistant/base:3.23 AS builder
RUN apk add --no-cache curl~8.22.0
ARG GOATCOUNTER_VERSION=v2.7.0
ARG OAUTH2_PROXY_VERSION=v7.15.3
ARG TARGETARCH

RUN set -eux; \
  case "${TARGETARCH}" in \
  amd64) SHA256="98d221cb9c8ef2bf76d8daa9cca647839f8d8b0bb5bc7400ff9337c5da834511" ;; \
  arm64) SHA256="ff5b2670b858bbe48802dfdc74130b6dcde2de9f5c1229b838eb9132769307dd" ;; \
  *) echo "unsupported arch: ${TARGETARCH}" >&2; exit 1 ;; \
  esac; \
  curl -fsSL -o /tmp/goatcounter.gz "https://github.com/arp242/goatcounter/releases/download/${GOATCOUNTER_VERSION}/goatcounter-${GOATCOUNTER_VERSION}-linux-${TARGETARCH}.gz"; \
  echo "${SHA256}  /tmp/goatcounter.gz" | sha256sum -c -; \
  gunzip -c /tmp/goatcounter.gz > /usr/bin/goatcounter; \
  chmod +x /usr/bin/goatcounter; \
  rm /tmp/goatcounter.gz

RUN --mount=from=common,source=_scripts/setup-oauth2-proxy.sh,target=/setup-oauth2-proxy.sh \
  sh /setup-oauth2-proxy.sh "${TARGETARCH}" "${OAUTH2_PROXY_VERSION}"

FROM ghcr.io/home-assistant/base:3.23
RUN apk add --no-cache caddy~2.11.4 openssl~3.5.9 jq~1.8.2
COPY --from=builder /usr/bin/goatcounter /usr/bin/goatcounter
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
  org.opencontainers.image.documentation="https://github.com/LouisBrunner/ha-addons/blob/main/goatcounter/README.md" \
  org.opencontainers.image.version="${BUILD_VERSION}"

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s \
  CMD /bin/caddy-healthcheck.sh
