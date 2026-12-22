#!/bin/sh
set -eu

LOCK="$1"
TARGETARCH="$2"

while read -r arch sha256 url dest; do
	[ "${arch}" = "${TARGETARCH}" ] || continue
	curl -fsSL --retry 3 -o "${dest}" "${url}"
	echo "${sha256}  ${dest}" | sha256sum -c -
	chmod 755 "${dest}"
done <"${LOCK}"
