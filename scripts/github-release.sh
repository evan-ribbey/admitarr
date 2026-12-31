#!/usr/bin/env bash
set -euo pipefail
version=$(cat VERSION)
[[ $(git rev-parse HEAD) == "$GITHUB_SHA" ]]
[[ $INDEX_DIGEST =~ ^sha256:[a-f0-9]{64}$ ]]
python3 scripts/check-assets.py --sealed
(cd dist && sha256sum -c SHA256SUMS)
jq -e --arg sha "$GITHUB_SHA" --arg v "$version" --arg d "$INDEX_DIGEST" \
  '.revision==$sha and .version==$v and .digest==$d' dist/image.json >/dev/null
[[ $(gh api "repos/$GITHUB_REPOSITORY" --jq .visibility) == "$ADMITARR_CHANNEL" ]]
if [[ $ADMITARR_CHANNEL == private ]]; then
    [[ $version == *-rc.* && $GITHUB_REF == refs/heads/main ]]
    [[ $(gh api "repos/$GITHUB_REPOSITORY/commits/main" --jq .sha) == "$GITHUB_SHA" ]]
    options=(--prerelease --latest=false --target "$GITHUB_SHA")
else
    [[ $ADMITARR_CHANNEL == public && $PUBLIC_VERSION == "$version" && $GITHUB_REF == "refs/tags/$version" ]]
    [[ ${GITHUB_REF_PROTECTED:-} == true ]]
    options=(--verify-tag)
    if [[ $version == *-rc.* ]]; then
        options+=(--prerelease --latest=false)
    fi
fi
notes="$RUNNER_TEMP/release.md"
awk -v heading="## $version" '/^## /{show=($0==heading); next} show' CHANGELOG.md > "$notes"
test -s "$notes"
printf '\n**Container** `ghcr.io/evan-ribbey/admitarr@%s`\n\n[Install and verify](https://github.com/%s/blob/%s/docs/RELEASE.md)\n' \
    "$INDEX_DIGEST" "$GITHUB_REPOSITORY" "$GITHUB_SHA" >> "$notes"
gh release create "$version" "${options[@]}" --title "Admitarr $version" --notes-file "$notes" dist/*
[[ $(gh api "repos/$GITHUB_REPOSITORY/commits/$version" --jq .sha) == "$GITHUB_SHA" ]]
verify=$(mktemp -d)
trap 'rm -rf "$verify"' EXIT
gh release download "$version" --dir "$verify"
cmp dist/SHA256SUMS "$verify/SHA256SUMS"
(cd "$verify" && sha256sum -c SHA256SUMS)
expected=false
if [[ $version == *-rc.* ]]; then expected=true; fi
[[ $(gh release view "$version" --json isPrerelease --jq .isPrerelease) == "$expected" ]]
gh release view "$version" --json url,isPrerelease,assets --jq '{url,isPrerelease,count:(.assets|length)}'
