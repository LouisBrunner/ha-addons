import 'go.just'
set default-list

jobs := "3"

check-all: (check "./... ./_common/testhelpers")

test addon="..." *flags:
    go test -p {{ jobs }} -parallel {{ jobs }} -timeout 90m ./{{ addon }} {{ flags }}

setup target:
    just _local-image {{ target }} docker compose exec -T devcontainer bash -c 'ha store reload >/dev/null && ha apps install local_{{ target }}'

deploy-local target:
    scp -rP 2020 {{ target }} root@homeassistant.local:/homeassistant/apps

devcontainer-start:
    bash -c 'docker compose up --build --force-recreate -d && trap "docker compose down" EXIT INT TERM HUP && just logs'

devcontainer:
    docker compose exec -it devcontainer bash

dev target:
    just _local-image {{ target }} hot -d {{ target }} just _rebuild {{ target }}

rebuild target:
    just _local-image {{ target }} just _rebuild {{ target }}

logs:
    docker compose exec devcontainer journalctl --no-tail -f -u hassio-supervisor -u hassio-bootstrap -u hassio-apparmor -u docker

[private]
_rebuild target:
    #!/usr/bin/env bash
    set -euo pipefail
    case "${HOT_CHANGED_FILES:-}" in
        *config.yaml*) script="bash _common/reset-cache.sh {{ target }}" ;;
        *) script="ha apps rebuild --force local_{{ target }} && ha apps start local_{{ target }}" ;;
    esac
    docker compose exec -T devcontainer bash -c "$script"

[positional-arguments]
[private]
_local-image target +command:
    #!/usr/bin/env bash
    set -euo pipefail
    config="$1/config.yaml"
    trap 'sed -i "" "s/^#image:/image:/" "$config"' EXIT
    trap 'exit 130' INT TERM HUP
    sed -i '' 's/^image:/#image:/' "$config"
    "${@:2}"
