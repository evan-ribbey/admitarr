#!/usr/bin/env bash
set -euo pipefail
version=$(cat VERSION)
revision=${GITHUB_SHA:?}
[[ $revision =~ ^[0-9a-f]{40}$ ]]
mkdir -p dist
for os in linux windows; do
    for arch in amd64 arm64; do
        file=dist/admitarr-relay-$os-$arch
        if [[ $os == windows ]]; then file+=.exe; fi
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -mod=readonly -trimpath -buildvcs=false \
            -ldflags="-s -w -X main.version=$version -X main.revision=$revision" \
            -o "$file" ./cmd/admitarr-relay
        go version -m -json "$file" | jq -e --arg os "$os" --arg arch "$arch" '
            (.Settings | map({key:.Key,value:.Value}) | from_entries) |
            .GOOS == $os and .GOARCH == $arch and .CGO_ENABLED == "0"' >/dev/null
    done
done
bin=dist/admitarr-relay-linux-amd64
[[ $("$bin" version) == "admitarr-relay $version revision=$revision linux/amd64" ]]
"$bin" license | cmp - LICENSE
