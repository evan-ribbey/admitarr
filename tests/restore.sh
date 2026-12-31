#!/usr/bin/env bash
# Rehearse the documented cold backup and offline invalidation with synthetic data.
set -euo pipefail
umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/live" "$work/restored"
bin="$work/admitarr"
CGO_ENABLED=0 go build -o "$bin" ./cmd/admitarr
export ADMITARR_DATA="$work/live" ADMITARR_URL=https://welcome.example.org
for guest in First Second; do
    "$bin" invite "$guest" >"$work/link" 2>"$work/hint"
    [[ $(wc -l < "$work/link") == 1 ]]
    grep -q '^https://welcome.example.org/#' "$work/link"
    grep -q 'Existing Pocket ID account' "$work/hint"
    if grep -q '/#' "$work/hint"; then exit 1; fi
done
tar -C "$work/live" -czf "$work/backup.tgz" .
revoke_all() {
    "$bin" list > "$work/ids"
    [[ $(wc -l < "$work/ids") == 2 ]]
    while read -r id _; do "$bin" revoke "$id"; done < "$work/ids"
    "$bin" list > "$work/remaining"
    [[ ! -s "$work/remaining" ]]
}
revoke_all
export ADMITARR_DATA="$work/restored"
tar -C "$ADMITARR_DATA" -xzf "$work/backup.tgz"
[[ $(stat -c '%a' "$ADMITARR_DATA/state.json") == 600 ]]
revoke_all
"$bin" invite Fresh >/dev/null
"$bin" list | grep -q '"Fresh"'
echo "Cold restore, offline revocation and fresh invitation passed"
