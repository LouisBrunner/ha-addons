#!/command/with-contenv bashio
# shellcheck shell=bash
set -e

source /usr/share/matrix/lib.sh

curl -fsS -o /dev/null "${HOMESERVER_URL}/_matrix/client/versions"

while read -r _ port _; do
	nc -z 127.0.0.1 "${port}"
done < <(enabled_bridges)
