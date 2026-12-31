#!/usr/bin/env bash
# Exercise the release control flow offline. No GitHub or registry credentials.
set -euo pipefail
sandbox=$(mktemp -d)
trap 'rm -rf "$sandbox"' EXIT
export GITHUB_REF=refs/heads/main GITHUB_REPOSITORY=evan-ribbey/admitarr
export GITHUB_ACTOR=fixture GITHUB_RUN_ID=1 GITHUB_RUN_ATTEMPT=1
export GITHUB_STEP_SUMMARY="$sandbox/summary" GH_TOKEN=fixture
export GITHUB_SHA
GITHUB_SHA=$(git rev-parse HEAD)
export RUNNER_TEMP="$sandbox" GITHUB_OUTPUT="$sandbox/output" ADMITARR_CHANNEL=private
export GIT_DIR
GIT_DIR=$(git rev-parse --absolute-git-dir)
cp -r scripts LICENSE THIRD_PARTY_NOTICES.md "$sandbox/"
cd "$sandbox"
mkdir dist admitarr-build
printf 'golang@sha256:%064d\n' 0 > admitarr-build/builder
echo 'v0.1.0-rc.2' > VERSION
export PATH="$sandbox:$PATH"
cat > "$sandbox/curl" <<'STUB'
#!/usr/bin/env bash
case "$scenario" in
    public) echo '{"visibility":"public"}' >"$DOCKER_CONFIG/package"; echo 200 ;;
    error) echo 503 ;;
    new) echo 404 ;;
    *) echo '{"visibility":"private"}' >"$DOCKER_CONFIG/package"; echo 200 ;;
esac
STUB
cat > "$sandbox/docker" <<'STUB'
#!/usr/bin/env bash
set -eu
a=$(printf 'a%.0s' {1..64})
b=$(printf 'b%.0s' {1..64})
c=$(printf 'c%.0s' {1..64})
echo "$*" >> "$GITHUB_STEP_SUMMARY.calls"
case "$1" in
    login) cat >/dev/null ;;
    tag) ;;
    push)
        if [[ $2 == *-amd64 ]]; then echo "digest: sha256:$a"; else echo "digest: sha256:$b"; fi ;;
    buildx)
        case "$3" in
            create) echo "{\"containerimage.descriptor\":{\"digest\":\"sha256:$c\"}}" >"$5" ;;
            inspect)
                if [[ $4 == *@sha256:* ]]; then
                    if [[ $scenario == mismatch ]]; then b=$a; fi
                    printf '{"manifests":[{"platform":{"os":"linux","architecture":"arm64"},"digest":"sha256:%s"},{"platform":{"os":"linux","architecture":"amd64"},"digest":"sha256:%s"}]}' "$b" "$a"
                elif [[ $scenario == duplicate ]]; then exit 0
                elif [[ $scenario == outage ]]; then echo 'timeout'; exit 1
                else echo "$4: not found"; exit 1
                fi ;;
            *) exit 1 ;;
        esac ;;
    *) exit 1 ;;
esac
STUB
chmod +x "$sandbox/curl" "$sandbox/docker"
for scenario in new private public error duplicate outage mismatch; do
    export scenario
    : > "$GITHUB_STEP_SUMMARY"
    : > "$GITHUB_STEP_SUMMARY.calls"
    if bash scripts/release.sh publish > "$sandbox/log" 2>&1; then
        [[ $scenario == private ]]
        grep -qE 'admitarr@sha256:c{64}' "$GITHUB_STEP_SUMMARY"
        grep -Fq ":$(cat VERSION) " "$GITHUB_STEP_SUMMARY.calls"
        if grep -q ':latest' "$GITHUB_STEP_SUMMARY.calls"; then exit 1; fi
        grep -Fq ":sha-$GITHUB_SHA " "$GITHUB_STEP_SUMMARY.calls"
    else
        [[ $scenario != private ]] || { cat "$sandbox/log"; exit 1; }
        [[ ! -s $GITHUB_STEP_SUMMARY ]]
        case "$scenario" in
            public|error|new) [[ ! -s $GITHUB_STEP_SUMMARY.calls ]] ;;
            duplicate|outage) if grep -q 'imagetools create' "$GITHUB_STEP_SUMMARY.calls"; then exit 1; fi ;;
        esac
    fi
    echo "$scenario passed"
done
# Only a protected, explicitly enabled version tag can target a public package.
export scenario=public ADMITARR_CHANNEL=public GITHUB_REF_PROTECTED=true
export PUBLIC_VERSION=v0.1.0 GITHUB_REF=refs/tags/v0.1.0
reject() {
    : > "$GITHUB_STEP_SUMMARY.calls"
    if bash scripts/release.sh publish > "$sandbox/log" 2>&1; then exit 1; fi
    [[ ! -s $GITHUB_STEP_SUMMARY.calls ]]
}
reject
(
    export PUBLIC_VERSION=v0.1.0-rc.2 GITHUB_REF=refs/tags/v0.1.0-rc.2
    PUBLIC_VERSION=v0.1.0 reject
    GITHUB_REF_PROTECTED=false reject
    GITHUB_REF=refs/tags/v0.1.0 reject
    bash scripts/release.sh publish > "$sandbox/log" 2>&1
    grep -Fq ':v0.1.0-rc.2 ' "$GITHUB_STEP_SUMMARY.calls"
    if grep -Eq ':(rc|latest|0\.1) ' "$GITHUB_STEP_SUMMARY.calls"; then exit 1; fi
    export INDEX_DIGEST="sha256:$(printf 'c%.0s' {1..64})"
    bash scripts/release.sh promote
    grep -Fq ":rc ghcr.io/evan-ribbey/admitarr@$INDEX_DIGEST" "$GITHUB_STEP_SUMMARY.calls"
    if grep -Eq ':(latest|0\.1) ' "$GITHUB_STEP_SUMMARY.calls"; then exit 1; fi
)
echo v0.1.0 >VERSION
PUBLIC_VERSION= reject
GITHUB_REF_PROTECTED=false reject
GITHUB_REF=refs/heads/main reject
scenario=private reject
bash scripts/release.sh publish > "$sandbox/log" 2>&1
if grep -Eq ':latest |:0\.1 ' "$GITHUB_STEP_SUMMARY.calls"; then exit 1; fi
export INDEX_DIGEST="sha256:$(printf 'c%.0s' {1..64})"
: > "$GITHUB_STEP_SUMMARY.calls"
if PUBLIC_VERSION= bash scripts/release.sh promote; then exit 1; fi
if INDEX_DIGEST=invalid bash scripts/release.sh promote; then exit 1; fi
if scenario=private bash scripts/release.sh promote; then exit 1; fi
[[ ! -s $GITHUB_STEP_SUMMARY.calls ]]
bash scripts/release.sh promote
grep -Fq "admitarr@$INDEX_DIGEST" "$GITHUB_STEP_SUMMARY.calls"
grep -q ':0.1 ' "$GITHUB_STEP_SUMMARY.calls"
grep -q ':latest ' "$GITHUB_STEP_SUMMARY.calls"
if grep -q ':rc ' "$GITHUB_STEP_SUMMARY.calls"; then exit 1; fi
cp LICENSE THIRD_PARTY_NOTICES.md dist/
echo "Mozilla Contributors" > dist/ca-certificates.txt
echo '{}' > dist/admitarr.cdx.json
for arch in amd64 arm64; do
    echo fixture > "dist/admitarr-relay-linux-$arch"
    echo fixture > "dist/admitarr-relay-windows-$arch.exe"
done
echo fixture > dist/.unexpected
if bash scripts/release.sh package 2>/dev/null; then exit 1; fi
rm dist/.unexpected
bash scripts/release.sh package
python3 scripts/check-assets.py --sealed
# Validate the GitHub flags and reported release type, without network access.
cat > "$sandbox/gh" <<'STUB'
#!/usr/bin/env bash
set -eu
case "$1 $2" in
    "api repos/$GITHUB_REPOSITORY") echo public ;;
    "api repos/$GITHUB_REPOSITORY/commits/$PUBLIC_VERSION") echo "$GITHUB_SHA" ;;
    "release create") printf '%s\n' "$@" > "$RUNNER_TEMP/flags" ;;
    "release download") cp dist/* "$5/" ;;
    "release view") echo "$prerelease" ;;
    *) exit 1 ;;
esac
STUB
chmod +x "$sandbox/gh"
for prerelease in false true; do
    export prerelease
    if [[ $prerelease == true ]]; then
        export PUBLIC_VERSION=v0.1.1-rc.1 GITHUB_REF=refs/tags/v0.1.1-rc.1
        echo "$PUBLIC_VERSION" >VERSION
        rm dist/SHA256SUMS
        bash scripts/release.sh publish > "$sandbox/log"
        bash scripts/release.sh package > "$sandbox/log"
    fi
    printf '## %s\n\nTest release\n' "$PUBLIC_VERSION" > CHANGELOG.md
    bash scripts/github-release.sh > "$sandbox/log"
    grep -Fxq -- --verify-tag flags
    if [[ $prerelease == true ]]; then
        grep -Fxq -- --prerelease flags
        grep -Fxq -- --latest=false flags
    elif grep -Eq -- '--prerelease|--latest=false' flags; then exit 1; fi
done
rm dist/ca-certificates.txt
if python3 scripts/check-assets.py --sealed 2>/dev/null; then exit 1; fi
jq -e '.subject[0].digest.sha256 == ("c"*64)' dist/provenance.json >/dev/null
echo "Public opt-in, tag, digest and provenance checks passed"
