#!/usr/bin/env bash
# Run against a local image only. No production data, proxy network or ports.
set -euo pipefail
image=${1:-admitarr:test}
# A standalone install must resolve .env and both default services outside the checkout.
(
    stack=$(mktemp -d)
    trap 'rm -rf "$stack"' EXIT
    cp examples/compose.yaml "$stack/compose.yaml"
    cp .env.example "$stack/.env"
    cd "$stack"
    unset COMPOSE_FILE COMPOSE_PROFILES ADMITARR_URL
    docker compose config --format json | jq -e '
        (.services | keys == ["admitarr","admitarr-admin"]) and
        all(.services[]; .image == "ghcr.io/evan-ribbey/admitarr:latest" and
            (has("build") | not) and .environment.ADMITARR_URL == "https://welcome.example.com" and
            any(.volumes[]; .target == "/data" and .source == (env.PWD + "/data")))' >/dev/null
    ADMITARR_BRAND_FROM_POCKET_ID=true docker compose config --format json | jq -e '
        all(.services[]; .environment.ADMITARR_BRAND_FROM_POCKET_ID == "true")' >/dev/null
    # Exercise the actual optional binds without starting listeners or contacting upstreams.
    mkdir -p data/branding secrets
    touch secrets/admin
    export TEST_IMAGE="$image"
    cat >compose.override.yaml <<'YAML'
services:
  admitarr:
    image: ${TEST_IMAGE}
  admitarr-admin:
    image: ${TEST_IMAGE}
YAML
    for service in admitarr admitarr-admin; do
        docker compose run --rm --no-deps --pull never "$service" version
    done
    # Exercise the effective filesystem permissions as the application UID.
    chmod 777 data/branding
    docker compose run --rm --no-deps --pull never -e ADMITARR_DATA=/data/branding admitarr-admin invite Fixture >/dev/null
    if docker compose run --rm --no-deps --pull never -e ADMITARR_DATA=/data/branding admitarr invite Fixture >/dev/null 2>&1; then
        echo "Guest service can write branding" >&2
        exit 1
    fi
    cat >>.env <<'ENV'

ADMITARR_TAILSCALE_FILE=./secrets/observer
ADMITARR_JELLYFIN_API=https://relay.example.ts.net:8443
ADMITARR_JELLYFIN_TAILSCALE_IP=100.90.80.70
ADMITARR_JELLYFIN_PROVIDER=home
ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator
ADMITARR_POCKET_GROUP_ID=10000000-0000-0000-0000-000000000001
ENV
    for service in admitarr admitarr-admin; do
        if docker compose run --rm --no-deps --pull never "$service" version 2>/dev/null; then
            echo "Missing credential accepted for $service" >&2
            exit 1
        fi
    done
    printf '%064d' 1 >secrets/admin
    echo fixture >secrets/observer
    echo fixture >secrets/operator
    chmod 644 secrets/*
    for missing in ADMITARR_JELLYFIN_API ADMITARR_JELLYFIN_PROVIDER ADMITARR_JELLYFIN_TAILSCALE_IP ADMITARR_POCKET_GROUP_ID; do
        service=admitarr
        expected=$missing
        if [[ $missing == ADMITARR_POCKET_GROUP_ID ]]; then
            service=admitarr-admin
            expected="check operator group"
        fi
        if env "$missing=" docker compose run --rm --no-deps --pull never "$service" >output 2>&1; then
            echo "Accepted missing $missing" >&2
            exit 1
        fi
        grep -Fq "$expected" output || { cat output; exit 1; }
    done
    for service in admitarr admitarr-admin; do
        docker compose run --rm --no-deps --pull never "$service" version
    done
)
export ADMITARR_POCKET_GROUP_ID=10000000-0000-0000-0000-000000000001
docker compose --project-directory . --env-file .env.example -f examples/bridge/compose.yaml -f examples/bridge/compose.provision.yaml \
    -f examples/bridge/compose.seerr.yaml --profile operator config --quiet
docker compose --project-directory . --env-file .env.example -f examples/bridge/compose.release.yaml --profile seerr --profile operator \
    config --format json | jq -e '
    (.services | length == 3) and
    all(.services[]; .image == "ghcr.io/evan-ribbey/admitarr:latest"
        and .read_only and .user == "65532:65532" and (has("build") | not)
        and ((.ports // []) | length == 0)) and
    ((.services["admitarr-seerr"].volumes // []) | length == 0) and
    all(.services.admitarr.volumes[]; .target != "/run/secrets/operator") and
    (.services.operator.logging.driver == "none")' >/dev/null
# Ingress and observer overlays must be independent of each other and the base.
export ADMITARR_JELLYFIN_API=https://relay.example.ts.net:8443
export ADMITARR_JELLYFIN_TAILSCALE_IP=100.90.80.70
export ADMITARR_JELLYFIN_PROVIDER=home
# A fresh checkout has no local compose.yaml. Check the tracked templates only.
git check-ignore -q compose.yaml
host=(docker compose --project-directory . --env-file .env.example -f examples/compose.yaml)
"${host[@]}" config --format json | jq -e '
    (.services | keys == ["admitarr","admitarr-admin"]) and
    (.services["admitarr-admin"] as $admin |
        $admin.command == ["admin"] and
        $admin.healthcheck.test == ["CMD","/admitarr","admin-healthcheck"] and
        $admin.network_mode == "host" and $admin.read_only and $admin.user == "65532:65532" and
        ($admin.ports // [] | length == 0) and
        ($admin.environment | keys | map(select(startswith("ADMITARR_BRAND_") | not)) == ["ADMITARR_ADMIN_BASE_PATH","ADMITARR_ADMIN_KEY_FILE","ADMITARR_ADMIN_OIDC_CLIENT_ID","ADMITARR_ADMIN_OIDC_GROUP","ADMITARR_ADMIN_OIDC_SECRET_FILE","ADMITARR_ADMIN_ORIGIN","ADMITARR_OPERATOR_KEY_FILE","ADMITARR_POCKET","ADMITARR_POCKET_GROUP_ID","ADMITARR_URL","GOMEMLIMIT"]) and
        $admin.environment.GOMEMLIMIT == "360MiB" and .services.admitarr.environment.GOMEMLIMIT == "176MiB" and
        ($admin.volumes | length == 3) and
        $admin.environment.ADMITARR_OPERATOR_KEY_FILE == "" and $admin.environment.ADMITARR_POCKET_GROUP_ID == "" and
        any($admin.volumes[]; .target == "/run/secrets/operator" and .source == "/dev/null" and .read_only) and
        any($admin.volumes[]; .target == "/data" and .source == (env.PWD + "/data")) and
        any($admin.volumes[]; .target == "/run/secrets/admin" and .read_only and .source == (env.PWD + "/secrets/admin"))) and
    (.services.admitarr.volumes | length == 3) and
    any(.services.admitarr.volumes[]; .target == "/data/branding" and .read_only and .source == (env.PWD + "/data/branding")) and
    (.services.admitarr.environment | .ADMITARR_JELLYFIN_ROUTE == "" and .ADMITARR_JELLYFIN_KEY_FILE == "" and .ADMITARR_JELLYFIN_API == "") and
    any(.services.admitarr.volumes[]; .target == "/run/secrets/jellyfin" and .source == "/dev/null" and .read_only) and
    all(.services[]; .image == "ghcr.io/evan-ribbey/admitarr:latest" and (has("build") | not)) and
    any(.services.admitarr.volumes[]; .source == (env.PWD + "/data"))' >/dev/null
# The default host file supports both features independently, without overlays.
(
    export ADMITARR_TAILSCALE_FILE=./secrets/observer
    "${host[@]}" config --format json | jq -e '
        .services["admitarr-admin"].environment.ADMITARR_OPERATOR_KEY_FILE == "" and
        (.services.admitarr.environment | .ADMITARR_JELLYFIN_ROUTE == "tailscale" and
         .ADMITARR_JELLYFIN_API == env.ADMITARR_JELLYFIN_API and
         .ADMITARR_JELLYFIN_PROVIDER == env.ADMITARR_JELLYFIN_PROVIDER and
         .ADMITARR_JELLYFIN_TAILSCALE_IP == env.ADMITARR_JELLYFIN_TAILSCALE_IP and
         .ADMITARR_JELLYFIN_KEY_FILE == "/run/secrets/jellyfin")' >/dev/null
    export ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator
    "${host[@]}" config --format json | jq -e '
        (.services["admitarr-admin"] as $a |
            $a.environment.ADMITARR_OPERATOR_KEY_FILE == "/run/secrets/operator" and
            $a.environment.ADMITARR_POCKET_GROUP_ID == env.ADMITARR_POCKET_GROUP_ID and
            any($a.volumes[]; .target == "/run/secrets/operator" and .source == (env.PWD + "/secrets/operator") and .read_only) and
            all($a.volumes[]; .target != "/run/secrets/jellyfin")) and
        any(.services.admitarr.volumes[]; .target == "/run/secrets/jellyfin" and .source == (env.PWD + "/secrets/observer") and .read_only) and
        all(.services.admitarr.volumes[]; .target != "/run/secrets/operator")' >/dev/null
    unset ADMITARR_TAILSCALE_FILE
    "${host[@]}" config --format json | jq -e '
        .services["admitarr-admin"].environment.ADMITARR_OPERATOR_KEY_FILE == "/run/secrets/operator" and
        .services.admitarr.environment.ADMITARR_JELLYFIN_KEY_FILE == ""' >/dev/null
)
"${host[@]}" -f examples/compose.tailscale.yaml --profile seerr --profile operator config --format json | jq -e '
    (.services | length == 4) and
    all(.services[]; .image == "ghcr.io/evan-ribbey/admitarr:latest" and (has("build") | not)) and
    all((.services.admitarr, .services["admitarr-seerr"]); .network_mode == "host" and
        .environment.ADMITARR_LOOPBACK_ONLY == "true" and
        ((.ports // []) | length == 0) and ((.networks // {}) | length == 0)) and
    (.services.admitarr.environment.ADMITARR_JELLYFIN_ROUTE == "tailscale") and
    (.services.operator.network_mode != "host") and
    all(.services.admitarr.volumes[]; .target != "/run/secrets/operator")' >/dev/null
ADMITARR_ADMIN_OIDC_CLIENT_ID=console ADMITARR_ADMIN_OIDC_GROUP=admins ADMITARR_ADMIN_ORIGIN=https://welcome.example.com ADMITARR_ADMIN_BASE_PATH=/admin \
    "${host[@]}" -f examples/compose.admin-provision.yaml config --format json | jq -e '
    (.services["admitarr-admin"] as $admin |
        $admin.environment.ADMITARR_ADMIN_OIDC_SECRET_FILE == "/run/secrets/admin-oidc" and
        $admin.environment.ADMITARR_ADMIN_OIDC_GROUP == "admins" and
        $admin.environment.ADMITARR_ADMIN_ORIGIN == $admin.environment.ADMITARR_URL and
        $admin.environment.ADMITARR_ADMIN_BASE_PATH == "/admin" and
        all($admin.volumes[]; .target != "/run/secrets/admin") and
        any($admin.volumes[]; .target == "/run/secrets/admin-oidc" and .read_only and .source == (env.PWD + "/secrets/admin-oidc"))) and
    all(.services.admitarr.volumes[]; .target == "/data" or (.target == "/data/branding" and .read_only) or .source == "/dev/null")' >/dev/null
admin=(docker compose --project-directory . --env-file .env.example -f examples/bridge/compose.release.yaml -f examples/compose.admin.yaml)
"${admin[@]}" config --format json | jq -e '
    .services["admitarr-admin"] |
    .network_mode == "host" and .read_only and .user == "65532:65532" and
    .command == ["admin"] and .healthcheck.test == ["CMD","/admitarr","admin-healthcheck"] and
    .image == "ghcr.io/evan-ribbey/admitarr:latest" and
    (.environment | has("ADMITARR_OPERATOR_KEY_FILE") | not) and
    all(.volumes[]; .target != "/run/secrets/operator")' >/dev/null
"${host[@]}" -f examples/compose.admin-provision.yaml config --format json | jq -e '
    (.services["admitarr-admin"].environment.ADMITARR_OPERATOR_KEY_FILE == "/run/secrets/operator") and
    all(.services.admitarr.volumes[]; .target == "/data" or (.target == "/data/branding" and .read_only) or .source == "/dev/null")' >/dev/null
# Compare actual values for all branding variables in both layouts.
(
    export ADMITARR_BRAND_FROM_POCKET_ID=true ADMITARR_BRAND_NAME="Family Movies" ADMITARR_BRAND_PROVIDER="Family Login"
    export ADMITARR_BRAND_TITLE=Welcome ADMITARR_BRAND_WELCOME=Hello ADMITARR_BRAND_SIGN_IN=Passkey
    export ADMITARR_BRAND_LIBRARY=Library ADMITARR_BRAND_TV=TV ADMITARR_BRAND_REQUESTS=Requests
    export ADMITARR_BRAND_LOGO=logo.png ADMITARR_BRAND_BACKGROUND=background.jpg ADMITARR_BRAND_PREVIEW=preview.webp
    for base in examples/compose.yaml examples/bridge/compose{,.release}.yaml; do
        args=(-f "$base")
        if [[ $base == examples/bridge/* ]]; then args+=(-f examples/compose.admin.yaml); fi
        docker compose --project-directory . --env-file .env.example "${args[@]}" config --format json |
            jq -e 'def brand: with_entries(select(.key | startswith("ADMITARR_BRAND_")));
                (env | brand) as $expected |
                all((.services.admitarr, .services["admitarr-admin"]); (.environment | brand) == $expected)' >/dev/null
    done
)
for base in compose.yaml compose.release.yaml; do
    stack=(docker compose --project-directory . --env-file .env.example -f "examples/bridge/$base" -f examples/compose.tailscale.yaml)
    "${stack[@]}" config --format json | jq -e '
        (.services.admitarr.ports // [] | length == 0) and
        .networks.proxy.external and
        (.services.admitarr.environment.ADMITARR_JELLYFIN_ROUTE == "tailscale")' >/dev/null
    "${stack[@]}" -f examples/bridge/compose.host.yaml --profile seerr --profile operator config --format json | jq -e '
        (.networks.proxy.external != true) and
        (.services.admitarr.ports | length == 1) and
        (.services.admitarr.ports[0] | .host_ip == "127.0.0.1" and .target == 8484) and
        (.services.admitarr.environment | .ADMITARR_JELLYFIN_API == env.ADMITARR_JELLYFIN_API
            and .ADMITARR_JELLYFIN_TAILSCALE_IP == env.ADMITARR_JELLYFIN_TAILSCALE_IP
            and .ADMITARR_JELLYFIN != .ADMITARR_JELLYFIN_API) and
        all(.services | to_entries[] | select(.key != "admitarr");
            (.value.environment | has("ADMITARR_JELLYFIN_KEY_FILE") | not)
            and ((.value.ports // []) | length == 0))' >/dev/null
done
common=(--read-only --network none --cap-drop ALL --security-opt no-new-privileges:true --env-file .env.example)
wizard=$(docker create "${common[@]}" --tmpfs /data:uid=65532,gid=65532,mode=0700 "$image")
helper=
cleanup() {
    docker rm -f "$wizard" >/dev/null
    if [[ -n $helper ]]; then docker rm -f "$helper" >/dev/null; fi
}
trap cleanup EXIT
[[ $(docker inspect --format '{{.Config.User}}' "$wizard") == 65532:65532 ]]
docker image save "$image" | python3 tests/image.py "$(docker image inspect --format '{{.Architecture}}' "$image")"
helper=$(docker create "${common[@]}" "$image" seerr-bridge)
docker start "$wizard" "$helper" >/dev/null
ready() {
    for i in {1..15}; do
        if docker exec "$1" /admitarr "$2" 2>/dev/null; then return 0; fi
        sleep 1
    done
    return 1
}
ready "$wizard" healthcheck
ready "$helper" bridge-healthcheck
docker exec "$wizard" /admitarr doctor
docker exec "$wizard" /admitarr license | cmp - LICENSE
docker exec "$wizard" /admitarr prune | grep -q "^0 expired"
docker exec "$wizard" /admitarr invite Pilot >/dev/null
docker exec "$wizard" /admitarr list | grep -q 'progress=0/4'
