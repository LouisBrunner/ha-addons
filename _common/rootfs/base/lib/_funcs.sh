# shellcheck shell=bash

validate_hostname() {
	local value="$1"
	if [[ "${value}" == *"://"* || "${value}" == *"/"* ]]; then
		bashio::log.fatal "hostname must not include a scheme or path, e.g. 'app.mydomain.com' not 'https://app.mydomain.com/'"
		exit 1
	fi
}

validate_external_url() {
	local value="$1"
	if [[ "${value}" != http://* && "${value}" != https://* ]]; then
		bashio::log.fatal "external_url must include a scheme, e.g. 'https://app.mydomain.com'"
		exit 1
	fi
}

if bashio::config.true 'debug'; then
	export __BASHIO_LOG_LEVEL=${__BASHIO_LOG_LEVEL_DEBUG}
fi
