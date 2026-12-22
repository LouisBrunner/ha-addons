#!/command/with-contenv bashio
# shellcheck shell=bash

source /lib/_funcs.sh
bashio::config.require 'hostname'
validate_hostname "$(bashio::config 'hostname')"

CADDY_EXTRA_VARS="$(jq -n --arg port "8080" '{upstream_port: $port}')"
export CADDY_EXTRA_VARS
