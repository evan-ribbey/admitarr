#!/usr/bin/env bash
set -euo pipefail

version=$(cat VERSION)
revision=${GITHUB_SHA:?Set the full checkout SHA}
image=ghcr.io/evan-ribbey/admitarr-server
if ! [[ $version =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$ &&
        $revision =~ ^[a-f0-9]{40}$ ]]; then
    echo "Expected vX.Y.Z or vX.Y.Z-rc.N and a full revision" >&2
    exit 1
fi

channel=${ADMITARR_CHANNEL:-private}
work=${RUNNER_TEMP:?}/admitarr-build

policy() {
    [[ ${GITHUB_REPOSITORY:-} == evan-ribbey/admitarr ]]
    [[ $(git rev-parse HEAD) == "$revision" ]]
    case "$channel" in
        private) [[ $GITHUB_REF == refs/heads/main && $version == *-rc.* ]] ;;
        public)
            [[ $version != *-rc.* && ${PUBLIC_VERSION:-} == "$version" ]]
            if [[ $GITHUB_REF == refs/heads/main ]]; then
                [[ $version == v0.1.0 && ${GITHUB_REPOSITORY_ID:-} == 1519727456 &&
                   $GITHUB_ACTOR == evan-ribbey && ${GITHUB_EVENT_NAME:-} == workflow_dispatch &&
                   ${LAUNCH_SHA:-} == "$revision" ]]
            else
                [[ $GITHUB_REF == "refs/tags/$version" && ${GITHUB_REF_PROTECTED:-} == true ]]
            fi ;;
        *) return 1 ;;
    esac
}

build() {
    policy
    mkdir "$work" dist
    [[ $(go env GOVERSION) == go1.26.12 ]]
    docker pull golang:1.26.12-bookworm
    builder=$(docker image inspect golang:1.26.12-bookworm --format '{{index .RepoDigests 0}}')
    [[ $builder =~ @sha256:[a-f0-9]{64}$ ]]
    echo "$builder" > "$work/builder"
    docker run --rm --network none "$builder" cat /etc/ssl/certs/ca-certificates.crt > "$work/roots.pem"
    test -s "$work/roots.pem"
    [[ $(docker run --rm --network none "$builder" go env GOVERSION) == "$(go env GOVERSION)" ]]
    docker run --rm --network none "$builder" cat /usr/share/doc/ca-certificates/copyright > dist/ca-certificates.txt
    cp LICENSE THIRD_PARTY_NOTICES.md dist/
    bash scripts/relay.sh
    for arch in amd64 arm64; do
        local ref=admitarr:release-$arch
        docker buildx build --platform "linux/$arch" --load --provenance=false \
            --build-arg "GO_IMAGE=$builder" --build-arg "VERSION=$version" --build-arg "REVISION=$revision" -t "$ref" .
        [[ $(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$ref") == "linux/$arch" ]]
        container=$(docker create --platform "linux/$arch" "$ref")
        docker cp "$container:/admitarr" "$work/admitarr-linux-$arch"
        docker rm "$container"
        if [[ $arch == amd64 ]]; then
            bash tests/container.sh "$ref"
            [[ $(docker run --rm --read-only --network none --cap-drop ALL "$ref" version) == \
               "admitarr $version revision=$revision linux/amd64" ]]
        else
            docker image save "$ref" | python3 tests/image.py arm64
        fi
    done
    python3 scripts/inventory.py "$work"
    go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
    for binary in "$work"/admitarr-linux-* dist/admitarr-relay-*; do
        govulncheck -mode=binary "$binary"
    done
}

registry_login() {
    tmp=$(mktemp -d)
    export DOCKER_CONFIG=$tmp
    trap 'rm -rf "$tmp"' EXIT
    # Require positive confirmation of the existing package visibility.
    status=$(curl --silent --show-error -o "$tmp/package" -w '%{http_code}' \
        -H "Authorization: Bearer ${GH_TOKEN:?}" \
        https://api.github.com/users/evan-ribbey/packages/container/admitarr-server)
    [[ $status == 200 ]] || { echo "Cannot verify package visibility (HTTP $status)" >&2; exit 1; }
    jq -e --arg channel "$channel" '.visibility == $channel' "$tmp/package" >/dev/null
    printf '%s' "$GH_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin
    unset GH_TOKEN
}

publish() {
    policy
    builder=$(cat "$work/builder")
    registry_login
    sources=()
    for arch in amd64 arm64; do
        ref="$image:build-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT-$arch"
        docker tag "admitarr:release-$arch" "$ref"
        docker push "$ref" | tee "$tmp/push"
        digest=$(sed -nE 's/.*digest: (sha256:[0-9a-f]{64}).*/\1/p' "$tmp/push")
        [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
        sources+=("$image@$digest")
    done
    # Both staging images now exist, so first publication and retries use the same tag checks.
    # Never treat a network or authorization failure as an unused tag.
    for tag in "$version" "sha-$revision"; do
        if docker buildx imagetools inspect "$image:$tag" >"$tmp/check" 2>&1; then
            echo "Refusing to replace $tag" >&2
            exit 1
        fi
        grep -Eqi 'manifest unknown|manifest_unknown|: not found$' "$tmp/check" || {
            cat "$tmp/check" >&2
            exit 1
        }
    done
    docker buildx imagetools create --metadata-file "$tmp/result" \
        -t "$image:$version" -t "$image:sha-$revision" "${sources[@]}"
    digest=$(jq -er '."containerimage.descriptor".digest' "$tmp/result")
    [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
    docker buildx imagetools inspect "$image@$digest" --raw | jq -e \
        --arg amd "${sources[0]#*@}" --arg arm "${sources[1]#*@}" \
        '([.manifests[] | [.platform.os, .platform.architecture, .digest]] | sort)
        == [["linux","amd64",$amd],["linux","arm64",$arm]]' >/dev/null
    jq -n --arg image "$image" --arg version "$version" --arg revision "$revision" \
        --arg builder "$builder" --arg digest "$digest" \
        --arg amd64 "${sources[0]#*@}" --arg arm64 "${sources[1]#*@}" \
        '{$image,$version,$revision,$builder,$digest,platforms:{$amd64,$arm64}}' > dist/image.json
    echo "digest=$digest" >> "$GITHUB_OUTPUT"
    echo "Published $image@$digest"
    {
        printf '### Admitarr %s\n\n' "$version"
        printf 'Commit `%s` · linux/amd64 and linux/arm64\n\n' "$revision"
        printf '`%s@%s`\n\n`ADMITARR_DIGEST=%s`\n' "$image" "$digest" "${digest#sha256:}"
    } >> "$GITHUB_STEP_SUMMARY"
}

# Public convenience tags must point at the very same index that passed both
# native checks, attestation and the release download check. Never rebuild it.
promote() {
    policy
    [[ $channel == public && ${INDEX_DIGEST:-} =~ ^sha256:[0-9a-f]{64}$ ]]
    registry_login
    minor=${version%.*}
    docker buildx imagetools create --metadata-file "$tmp/result" \
        -t "$image:${minor#v}" -t "$image:latest" "$image@$INDEX_DIGEST"
    jq -e --arg digest "$INDEX_DIGEST" '."containerimage.descriptor".digest == $digest' "$tmp/result" >/dev/null
}

case "${1:-}" in
    build) build ;;
    publish) publish ;;
    promote) promote ;;
    package)
        policy
        python3 scripts/inventory.py
        python3 scripts/check-assets.py
        (cd dist && sha256sum -- * > SHA256SUMS && sha256sum -c SHA256SUMS)
        ;;
    *) echo "Expected build, publish, package or promote" >&2; exit 2 ;;
esac
