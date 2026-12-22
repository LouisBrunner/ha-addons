#!/command/with-contenv bashio
# shellcheck shell=bash
set -e

source /usr/share/matrix/lib.sh

readonly S6_RC_DIR=/etc/s6-overlay/s6-rc.d

while read -r name _ binary _; do
	service="${S6_RC_DIR}/bridge-${name}"
	bashio::log.info "Enabling the ${name} bridge"
	mkdir -p "${service}/dependencies.d"
	echo longrun >"${service}/type"
	touch "${service}/dependencies.d/continuwuity"
	printf '#!/command/with-contenv bashio\nexec /usr/share/matrix/run-bridge.sh %s %s\n' "${name}" "${binary}" >"${service}/run"
	chmod 755 "${service}/run"
	touch "${S6_RC_DIR}/user/contents.d/bridge-${name}"
done < <(enabled_bridges)
