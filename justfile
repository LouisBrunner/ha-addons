import 'go.just'

mod common '_common'

inside_docker := path_exists("/.indocker")

default:
    @just --list

vet-all: (vet "./... ./_common/testhelpers/")

jobs := "3"

test addon="..." *flags:
    go test -p {{ jobs }} -parallel {{ jobs }} -timeout 90m ./{{ addon }} {{ flags }}

setup target:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "{{ inside_docker }}" = "true" ]; then
        just dev-serve-common
        ha store reload >/dev/null
        ha apps install local_{{ target }}
    else
        just common::tarball >/dev/null
        lifecycle -s sed -i '' 's/^image:/#image:/' {{ target }}/config.yaml % -e sed -i '' 's/^#image:/image:/' {{ target }}/config.yaml % -- \
            docker compose exec -T devcontainer just setup {{ target }}
    fi

deploy-local target:
    scp -rP 2020 {{ target }} root@homeassistant.local:/homeassistant/apps

devcontainer-start:
    bash -c 'docker compose up --build --force-recreate -d && trap "docker compose down" EXIT INT TERM HUP && just logs'

devcontainer:
    docker compose exec -it devcontainer bash

dev target:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "{{ inside_docker }}" = "true" ]; then
        echo "> Unsupported inside the container"
    else
        echo "# Developing {{ target }}"
        hot -d {{ target }} -d _common -e dist just rebuild {{ target }}
    fi

dev-serve-common:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "{{ inside_docker }}" = "true" ]; then
        docker inspect common-serve >/dev/null 2>&1 \
            || docker run -d --name common-serve -p 8787:80 -v {{ justfile_directory() }}/_common/dist:/usr/share/nginx/html:ro nginx:alpine >/dev/null
    else
        echo "# Unsupported outside the container"
    fi

rebuild target:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "{{ inside_docker }}" = "true" ]; then
        just dev-serve-common
        just rebuild-actual {{ target }}
    else
        just common::tarball >/dev/null
        lifecycle -s sed -i '' 's/^image:/#image:/' {{ target }}/config.yaml % -e sed -i '' 's/^#image:/image:/' {{ target }}/config.yaml % -- \
            docker compose exec -T -e HOT_CHANGED_FILES devcontainer just rebuild {{ target }}
    fi

rebuild-actual target:
    #!/usr/bin/env bash
    set -euo pipefail
    case "${HOT_CHANGED_FILES:-}" in
        *config.yaml*) bash _common/reset-cache.sh {{ target }} ;;
        *) ha apps rebuild --force local_{{ target }} && ha apps start local_{{ target }} ;;
    esac

logs:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "{{ inside_docker }}" = "true" ]; then
        journalctl --no-tail -f -u hassio-supervisor -u hassio-bootstrap -u hassio-apparmor -u docker
    else
        docker compose exec devcontainer just logs
    fi
