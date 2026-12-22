#!/command/with-contenv bashio
# shellcheck shell=bash
set -e

source /lib/_funcs.sh
source /usr/share/matrix/lib.sh

readonly OWNER_MARKER=/data/owner-created
readonly REGISTERED_FILE=/data/registered-appservices
readonly DOUBLE_PUPPET_REG=/data/doublepuppet.yaml
readonly RENDER_DIR=/run/matrix
readonly SETUP_LOG=/run/matrix/setup.log
readonly SETUP_TIMEOUT_S=180
readonly TOKEN_PLACEHOLDER="This value is generated when generating the registration"
readonly FENCE='```'

render_bridge_config() {
	local name="$1" port="$2" style="$3" as_token="$4" hs_token="$5"
	local network
	network="$(bashio::addon.config | jq -c --arg name "${name}" '.bridges[$name] // {} | del(.enabled)')"
	if [[ -f "${SHARE_DIR}/jq/${name}.jq" ]]; then
		network="$(jq -c -f "${SHARE_DIR}/jq/${name}.jq" <<<"${network}")"
	fi
	jq -n -f "${SHARE_DIR}/jq/${style}.jq" \
		--arg homeserver "${HOMESERVER_URL}" \
		--arg server_name "${SERVER_NAME}" \
		--arg owner "${OWNER_MXID}" \
		--arg name "${name}" \
		--argjson port "${port}" \
		--arg as_token "${as_token}" \
		--arg hs_token "${hs_token}" \
		--arg double_puppet_token "${DOUBLE_PUPPET_TOKEN}" \
		--argjson debug "${DEBUG}" \
		--argjson network "${network}" \
		>"${BRIDGES_DIR}/${name}/config.yaml"
	chown "${RUN_USER}:${RUN_USER}" "${BRIDGES_DIR}/${name}/config.yaml"
	chmod 600 "${BRIDGES_DIR}/${name}/config.yaml"
}

check_required_options() {
	local name="$1" required="$2" key
	[[ "${required}" == "-" ]] && return 0
	for key in ${required//,/ }; do
		if ! bashio::addon.config | jq -e --arg name "${name}" --arg key "${key}" '(.bridges[$name][$key] // empty) | length > 0' >/dev/null; then
			bashio::log.fatal "bridges.${name}.${key} is required when the ${name} bridge is enabled"
			exit 1
		fi
	done
}

setup_bridge() {
	local name="$1" port="$2" binary="$3" style="$4" required="$5"
	local dir="${BRIDGES_DIR}/${name}"
	local registration="${dir}/registration.yaml"
	local as_token="${TOKEN_PLACEHOLDER}" hs_token="${TOKEN_PLACEHOLDER}"

	check_required_options "${name}" "${required}"
	mkdir -p "${dir}"
	chown "${RUN_USER}:${RUN_USER}" "${dir}"

	if [[ -s "${registration}" && "$(cat "${dir}/server_name" 2>/dev/null)" == "${SERVER_NAME}" ]]; then
		as_token="$(registration_value "${registration}" as_token)"
		hs_token="$(registration_value "${registration}" hs_token)"
		render_bridge_config "${name}" "${port}" "${style}" "${as_token}" "${hs_token}"
	else
		bashio::log.info "Generating the ${name} bridge registration..."
		rm -f "${registration}"
		render_bridge_config "${name}" "${port}" "${style}" "${as_token}" "${hs_token}"
		s6-setuidgid "${RUN_USER}" "/usr/bin/${binary}" -c "${dir}/config.yaml" -r "${registration}" -g >/dev/null
		render_bridge_config "${name}" "${port}" "${style}" "$(registration_value "${registration}" as_token)" "$(registration_value "${registration}" hs_token)"
		printf '%s' "${SERVER_NAME}" >"${dir}/server_name"
	fi
	chmod 600 "${registration}"
}

write_double_puppet_registration() {
	local as_token hs_token sender
	if [[ -s "${DOUBLE_PUPPET_REG}" ]]; then
		as_token="$(registration_value "${DOUBLE_PUPPET_REG}" as_token)"
		hs_token="$(registration_value "${DOUBLE_PUPPET_REG}" hs_token)"
		sender="$(registration_value "${DOUBLE_PUPPET_REG}" sender_localpart)"
	else
		as_token="$(openssl rand -hex 32)"
		hs_token="$(openssl rand -hex 32)"
		sender="doublepuppet$(openssl rand -hex 8)"
	fi
	printf '%s\n' \
		"id: doublepuppet" \
		"url:" \
		"as_token: ${as_token}" \
		"hs_token: ${hs_token}" \
		"sender_localpart: ${sender}" \
		"rate_limited: false" \
		"namespaces:" \
		"  users:" \
		"    - regex: '@.*:${SERVER_NAME//./\\.}'" \
		"      exclusive: false" \
		>"${DOUBLE_PUPPET_REG}"
	chmod 600 "${DOUBLE_PUPPET_REG}"
	DOUBLE_PUPPET_TOKEN="${as_token}"
}

register_command() {
	printf 'appservices register\n%syaml\n%s\n%s' "${FENCE}" "$(cat "$1")" "${FENCE}"
}

bashio::config.require 'hostname'
bashio::config.require 'owner.username'
PUBLIC_HOSTNAME="$(bashio::config 'hostname')"
validate_hostname "${PUBLIC_HOSTNAME}"
SERVER_NAME="${PUBLIC_HOSTNAME}"
if bashio::config.has_value 'server_name'; then
	SERVER_NAME="$(bashio::config 'server_name')"
	validate_hostname "${SERVER_NAME}"
fi
OWNER_MXID="@$(bashio::config 'owner.username'):${SERVER_NAME}"
DEBUG=false
if bashio::config.true 'debug'; then
	DEBUG=true
fi

OIDC=false
if bashio::config.has_value 'oidc.issuer'; then
	bashio::config.require 'oidc.client_id'
	bashio::config.require.safe_password 'oidc.client_secret'
	OIDC=true
fi

OWNER_PASSWORD=""
if bashio::config.has_value 'owner.password'; then
	bashio::config.require.safe_password 'owner.password'
	OWNER_PASSWORD="$(bashio::config 'owner.password')"
	if [[ "${OWNER_PASSWORD}" =~ [[:space:]] ]]; then
		bashio::log.fatal "owner.password must not contain whitespace"
		exit 1
	fi
fi
if [[ "${OIDC}" == true ]]; then
	OWNER_PASSWORD=""
elif [[ -z "${OWNER_PASSWORD}" ]] && ! bashio::fs.file_exists "${OWNER_MARKER}"; then
	bashio::log.fatal "owner.password is required to create the owner account (or configure oidc)"
	exit 1
fi

mkdir -p /data/matrix "${BRIDGES_DIR}" "${RENDER_DIR}"
chown "${RUN_USER}:${RUN_USER}" /data/matrix "${BRIDGES_DIR}" "${RENDER_DIR}"

write_double_puppet_registration

commands=()
registered=(doublepuppet)
commands+=("$(register_command "${DOUBLE_PUPPET_REG}")")
while read -r name port binary style required; do
	setup_bridge "${name}" "${port}" "${binary}" "${style}" "${required}"
	registered+=("${name}")
	commands+=("$(register_command "${BRIDGES_DIR}/${name}/registration.yaml")")
done < <(enabled_bridges)

if bashio::fs.file_exists "${REGISTERED_FILE}"; then
	while read -r previous; do
		if [[ -n "${previous}" && " ${registered[*]} " != *" ${previous} "* ]]; then
			bashio::log.info "Unregistering the disabled ${previous} bridge..."
			commands=("appservices unregister ${previous}" "${commands[@]}")
		fi
	done <"${REGISTERED_FILE}"
fi

create_owner=false
if [[ -n "${OWNER_PASSWORD}" ]] && ! bashio::fs.file_exists "${OWNER_MARKER}"; then
	create_owner=true
	commands+=("users create $(bashio::config 'owner.username') ${OWNER_PASSWORD}")
fi

bashio::addon.config | jq \
	--arg server_name "${SERVER_NAME}" \
	--arg owner_mxid "${OWNER_MXID}" \
	--argjson debug "${DEBUG}" \
	--argjson oidc "${OIDC}" \
	'{
		hostname: .hostname,
		server_name: $server_name,
		owner_mxid: $owner_mxid,
		allow_registration: (.allow_registration // false),
		registration_token: (.registration_token // ""),
		allow_federation: (if .allow_federation == null then true else .allow_federation end),
		allow_encryption: (if .allow_encryption == null then true else .allow_encryption end),
		allow_public_room_directory: (.allow_public_room_directory // false),
		max_request_size: (((.upload_max_size_mb // 20) * 1048576) | tostring),
		oidc: (if $oidc then .oidc else null end),
		debug: $debug
	}' \
	| tempio -template "${SHARE_DIR}/continuwuity.toml.gtpl" -out "${RENDER_DIR}/continuwuity.toml"
chown "${RUN_USER}:${RUN_USER}" "${RENDER_DIR}/continuwuity.toml"
chmod 600 "${RENDER_DIR}/continuwuity.toml"

args=(-c "${RENDER_DIR}/continuwuity.toml" --test smoke)
for command in "${commands[@]}"; do
	args+=(--execute "${command}")
done

bashio::log.info "Registering ${#registered[@]} appservice(s) with the homeserver..."
set +e
timeout "${SETUP_TIMEOUT_S}" s6-setuidgid "${RUN_USER}" /usr/bin/continuwuity "${args[@]}" >"${SETUP_LOG}" 2>&1
code=$?
set -e
if ((code != 0)); then
	bashio::log.fatal "Homeserver setup failed (exit code ${code}):"
	grep -vF -- "${OWNER_PASSWORD:-@@no-password@@}" "${SETUP_LOG}" || true
	exit 1
fi
if [[ "${DEBUG}" == true ]]; then
	grep -vF -- "${OWNER_PASSWORD:-@@no-password@@}" "${SETUP_LOG}" || true
fi

printf '%s\n' "${registered[@]}" >"${REGISTERED_FILE}"
if [[ "${create_owner}" == true ]]; then
	touch "${OWNER_MARKER}"
fi
