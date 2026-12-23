import 'go.just'
set default-list

check-all: (check "./... ./_common/testhelpers")

[arg("jobs", long)]
test addon="..." jobs="3" *flags:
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
    #!/bin/zsh -euo pipefail

    case "${HOT_CHANGED_FILES:-}" in
        *config.yaml*) script="just _reset-cache {{ target }}" ;;
        *) script="ha store reload && ha apps rebuild --force local_{{ target }} && ha apps start local_{{ target }}" ;;
    esac
    docker compose exec -T devcontainer bash -c "$script"

[private]
_reset-cache target:
    #!/bin/zsh -euopipefail

    slug="local_{{ target }}"
    jq --arg slug "${slug}" '.user[$slug].version = "0.0.0"' /mnt/supervisor/apps.json >/tmp/apps.json.new
    mv /tmp/apps.json.new /mnt/supervisor/apps.json

    ha supervisor restart >/dev/null

    for _ in $(seq 1 10); do
    	ha apps update "${slug}" >/dev/null 2>&1 && exit 0
    	sleep 1
    done

    echo "reset-cache: gave up waiting for 'ha apps update ${slug}' to succeed" >&2
    exit 1

[positional-arguments]
[private]
_local-image target +command:
    #!/bin/zsh -euo pipefail

    config="$1/config.yaml"
    trap 'sed -i "" "s/^#image:/image:/" "$config"' EXIT
    trap 'exit 130' INT TERM HUP
    sed -i '' 's/^image:/#image:/' "$config"
    "${@:2}"
