#!/command/with-contenv bashio
# shellcheck shell=bash
set -e

source /usr/share/matrix/lib.sh

readonly NAME="$1"
readonly BINARY="$2"

bashio::log.info "Waiting for the homeserver to be ready..."
wait_for_homeserver

bashio::log.info "Starting the ${NAME} bridge..."
cd "${BRIDGES_DIR}/${NAME}"
exec s6-setuidgid "${RUN_USER}" "/usr/bin/${BINARY}" -c config.yaml -r registration.yaml -n
