# syntax=docker/dockerfile:1

FROM scratch AS common
#checkov:skip=CKV_DOCKER_4: same behavior as COPY + extraction
ADD --unpack http://localhost:8787/common.tar.gz /

FROM golang:1.27.2-alpine3.24 AS go-builder
RUN apk add --no-cache gcc~15.2.0 musl-dev~1.2.6
WORKDIR /src

FROM go-builder AS mautrix-irc
ARG IRC_COMMIT=b27a77861ab7b6bb3c01677d27a4818f22f8fe6a
ARG IRC_SHA256=e63ba8ff481514b65f25a15b4412d50894c69607a1b360c2b83cac3e06ef4bc5
RUN wget -qO irc.tar.gz "https://github.com/mautrix/irc/archive/${IRC_COMMIT}.tar.gz" \
  && echo "${IRC_SHA256}  irc.tar.gz" | sha256sum -c - \
  && tar -xzf irc.tar.gz --strip-components=1
RUN --mount=type=cache,target=/root/.cache/go-build \
  --mount=type=cache,target=/go/pkg/mod \
  go build -ldflags "-s -w -X main.Commit=${IRC_COMMIT} -linkmode external -extldflags '-static'" -o /mautrix-irc ./cmd/mautrix-irc

FROM ghcr.io/home-assistant/base:3.23
RUN apk add --no-cache jq~1.8.2 curl~8.22.0 openssl~3.5.9 netcat-openbsd~1.234.1 ffmpeg~8.0.1 \
  && addgroup -g 1337 -S matrix \
  && adduser -u 1337 -S -G matrix -H -h /data matrix

ARG TARGETARCH
COPY rootfs/usr/share/matrix/install-binaries.sh rootfs/usr/share/matrix/binaries.lock /tmp/matrix/
RUN sh /tmp/matrix/install-binaries.sh /tmp/matrix/binaries.lock "${TARGETARCH}" \
  && rm -r /tmp/matrix

ENV S6_STAGE2_HOOK=/etc/s6-overlay/scripts/stage2-hook.sh

COPY --from=mautrix-irc /mautrix-irc /usr/bin/mautrix-irc
COPY --from=common /base /
COPY rootfs /

ARG BUILD_VERSION
LABEL \
  maintainer="Louis Brunner <opensource@e.lbrunner.net>" \
  org.opencontainers.image.authors="Louis Brunner <opensource@e.lbrunner.net>" \
  org.opencontainers.image.vendor="Louis Brunner's Home Assistant Apps" \
  org.opencontainers.image.licenses="MPL-2.0" \
  org.opencontainers.image.source="https://github.com/LouisBrunner/ha-addons" \
  org.opencontainers.image.url="https://github.com/LouisBrunner/ha-addons" \
  org.opencontainers.image.documentation="https://github.com/LouisBrunner/ha-addons/blob/main/matrix/README.md" \
  org.opencontainers.image.version="${BUILD_VERSION}"

HEALTHCHECK --interval=30s --timeout=5s --start-period=60s \
  CMD /etc/healthcheck.sh
