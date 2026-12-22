# shellcheck shell=bash

readonly SHARE_DIR=/usr/share/matrix
export BRIDGES_DIR=/data/bridges
readonly HOMESERVER_URL=http://127.0.0.1:8008
export RUN_USER=matrix

enabled_bridges() {
	local name rest
	while read -r name rest; do
		if bashio::config.true "bridges.${name}.enabled"; then
			echo "${name} ${rest}"
		fi
	done <"${SHARE_DIR}/bridges.list"
}

wait_for_homeserver() {
	until curl -fsS -o /dev/null "${HOMESERVER_URL}/_matrix/client/versions"; do
		sleep 1
	done
}

registration_value() {
	awk -v key="$2:" '$1 == key { print $2; exit }' "$1"
}
