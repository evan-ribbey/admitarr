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
        ($admin.environment | keys == ["ADMITARR_ADMIN_BASE_PATH","ADMITARR_ADMIN_KEY_FILE","ADMITARR_ADMIN_OIDC_CLIENT_ID","ADMITARR_ADMIN_OIDC_GROUP","ADMITARR_ADMIN_OIDC_SECRET_FILE","ADMITARR_ADMIN_ORIGIN","ADMITARR_POCKET","ADMITARR_URL"]) and
        ($admin.volumes | length == 2) and
        any($admin.volumes[]; .target == "/data" and .source == (env.PWD + "/data")) and
        any($admin.volumes[]; .target == "/run/secrets/admin" and .read_only and .source == (env.PWD + "/secrets/admin"))) and
    (.services.admitarr.volumes | length == 1) and
    all(.services[]; .image == "ghcr.io/evan-ribbey/admitarr:latest" and (has("build") | not)) and
    (.services.admitarr.volumes[0].source == (env.PWD + "/data"))' >/dev/null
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
    all(.services.admitarr.volumes[]; .target == "/data")' >/dev/null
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
    all(.services.admitarr.volumes[]; .target == "/data")' >/dev/null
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
