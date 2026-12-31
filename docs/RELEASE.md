[Admitarr](../README.md) / [Docs](README.md) / Deployment

# Komodo and GHCR

For a pinned deployment, verify the release and copy the **multi-platform index digest**. Use the same digest for the wizard, dashboard, operator and Seerr helper. For unreleased changes, [build from source](QUICKSTART.md).

[Changelog](../CHANGELOG.md) · [Upgrade and rollback](#upgrade-and-rollback) · [Earlier installations](#earlier-installations) · [Publication checklist](PUBLIC.md)

## Verify release assets

The signed v0.1.0 metadata records the retired launch package. Pull `ghcr.io/evan-ribbey/admitarr` using the verified index digest below. If you use the v0.1.0 Compose templates, replace the old image name in each service and keep the digest unchanged.

Choose a completed build from [GitHub Releases](https://github.com/evan-ribbey/admitarr/releases). Check out the corresponding tag in a separate directory. Confirm the revision in the [Release workflow](https://github.com/evan-ribbey/admitarr/actions/workflows/release.yml) matches your checkout.

On Linux, run these commands from that checkout with GitHub CLI, jq and sha256sum.

```bash
(
  set -eu
  tag=$(cat VERSION)
  revision=$(git rev-parse HEAD)
  downloads=$(mktemp -d)
  echo "Release files in $downloads"
  cd "$downloads"
  gh release download "$tag" --repo evan-ribbey/admitarr
  sha256sum -c SHA256SUMS
  jq -er --arg tag "$tag" --arg rev "$revision" '
    select(.version == $tag and .revision == $rev and
           (.image == "ghcr.io/evan-ribbey/admitarr" or ($tag == "v0.1.0" and .image == "ghcr.io/evan-ribbey/admitarr-server")) and
           (.digest | test("^sha256:[0-9a-f]{64}$"))) |
    .digest | sub("^sha256:"; "")' image.json
)
```

Compare the final 64 hex digits with `ADMITARR_DIGEST` in the workflow summary. Stop on any mismatch.

| File | Purpose |
| --- | --- |
| `image.json` | GHCR index digest, platform digests, builder and revision |
| `admitarr-relay-*` | Optional standalone relay for Linux or Windows on AMD64 and ARM64 |
| `admitarr.cdx.json` | CycloneDX inventory of the six executables, Go standard library and wizard trust bundle |
| `provenance.json` | Unsigned build record linking the source, run, index and assets |
| `SHA256SUMS` | SHA-256 checksums of the other release assets |

Checksums detect changed downloads. Verify the source of the checksums independently. Private builds do not create public transparency records. Public releases require GitHub attestations for the assets and image digest.

## Deploy

1. Find a successful [Release](https://github.com/evan-ribbey/admitarr/actions/workflows/release.yml) run. Confirm package visibility and verify **ADMITARR_DIGEST** above.
2. Pull the public image by digest. No registry credentials are required.
3. In Komodo, set the stack directory to the repository root and disable automatic builds and updates. Keep local settings outside tracked templates.
4. Configure the files below. Keep the project name, data path and network stable across upgrades.

| Setting | Value |
| --- | --- |
| Host networking | Copy [the default](../examples/compose.yaml) to `compose.yaml`. Replace `build: .` with the commented `image` line under `x-runtime`. |
| Shared network | Alternatively copy [the bridge release file](../examples/bridge/compose.release.yaml) to `compose.yaml`. |
| `ADMITARR_DIGEST` | The 64 hex digits of the multi-platform index digest. Never use a staging tag, commit or architecture digest. |
| Guest URLs and storage | Prepare [storage and secrets](QUICKSTART.md#1-prepare-the-host) and [guest addresses](QUICKSTART.md#2-set-the-guest-addresses). Preserve your image selection. |
| Admin console | The current host base requires [Pocket ID sign-in](ADMIN.md#pocket-id-sign-in) or a [private admin key](ADMIN.md#start-the-dashboard). Preserve it across upgrades. |
| Optional overrides | Edit your local `compose.yaml` for [reader](PROVISION.md#check-for-a-passkey) or [observer](JELLYFIN.md) settings. Preserve the pinned image. |
| Network | Choose [host, shared Docker or Tailscale overlays](NETWORKING.md) supported by your image. |
| Optional Seerr helper | Enable `COMPOSE_PROFILES=seerr` and `ADMITARR_SEERR_BRIDGE=true` after [routing the helper](SEERR.md#route-the-helper). |

### Start and confirm

For a single file, leave `COMPOSE_FILE` unset. If you use [overlays](../examples/README.md#optional-overlays), list them after your local base in Komodo’s order. When upgrading, [back up first](#upgrade-and-rollback).

```bash
docker compose config --quiet
docker compose pull
docker compose up -d --no-build --wait
docker compose exec -T admitarr /admitarr version
docker compose exec -T admitarr /admitarr doctor
```

Compare the version and full revision with the workflow summary. Confirm observer modes and test a disposable invitation. If using Seerr, run its [health check](SEERR.md#start-the-helper).

The one-shot operator is included in the release stack. Follow [provisioning](PROVISION.md) and skip the source build step.

## Upgrade and rollback

> [!WARNING]
> An old snapshot can reactivate revoked invitations and sessions. Never serve restored data before invalidating old records.

Check the [4 MiB storage limit](OPERATIONS.md#storage-and-retention) before switching versions. Pilot releases use snapshot version 1.

### Before replacing containers

- [ ] Keep the previous digest, configuration, secret references and image. For a source build, keep the old image and stack definition.
- [ ] Pull the new image before downtime. Pause invitations and provisioning.
- [ ] Stop the wizard, admin console and any active operator before copying state. Back up the entire local data directory to protected storage outside the project. Preserve ownership and modes.

<details>
<summary>Example backup with a private directory already mounted</summary>

```bash
archive="/private-backups/admitarr-$(date -u +%Y%m%dT%H%M%S).tgz"
sudo tar -C ./data -czf "$archive" . &&
  sudo chmod 0600 "$archive" &&
  sudo tar -tzf "$archive" >/dev/null
```

Never commit the archive. Confirm you can restore it in an isolated environment.

</details>

### Switch versions

Apply the new digest and matching Compose configuration. Start a single stack and verify health, version, doctor and the [pilot checks](PILOT.md) before issuing invitations.

### If something fails

1. Stop all writers. Restore the previous digest, configuration and profiles.
2. Keep current data if the previous binary supports it. Older writers may discard fields. Keep the operator, dashboard and wizard on the same build.
3. If the state is incompatible, preserve the failed directory. Restore the matching backup to an empty private data directory.
4. Keep the public service offline. Using the rollback configuration, list and revoke **every restored record**.

```bash
docker compose run --rm --no-deps admitarr list
docker compose run --rm --no-deps admitarr revoke INVITATION_ID
docker compose run --rm --no-deps admitarr list
```

Verify the list is empty before restarting. Reconcile upstream accounts, login codes and sessions before issuing fresh invitations.

## Earlier installations

For an RC8 deployment, clone this repository into a separate directory. Preserve local overrides, secrets, project name, origin, proxy routes and storage. Back up the stopped stack before switching all services to the public image and digest. Follow [upgrade and rollback](#upgrade-and-rollback).

## Publish

**Subsequent releases are disabled by default.** After the [publication checks](PUBLIC.md), separately approve repository and package visibility. Protect `v*` tags, restrict package writes and set the repository variable `ADMITARR_PUBLIC_VERSION` to one exact stable version. Push the matching protected tag at the reviewed commit with the same `VERSION` and changelog heading. Clear the variable after release. Public builds require the package to already be public. Neither workflow changes visibility.

| Tag | Purpose |
| --- | --- |
| `build-RUN-ATTEMPT-ARCH` | Per-architecture staging image |
| `ghcr.io/evan-ribbey/admitarr:VERSION` | Versioned index |
| `ghcr.io/evan-ribbey/admitarr:sha-COMMIT` | Index for the exact revision |

The public workflow moves the major.minor and `latest` tags only after native checks, attestations and release download verification succeed. If only promotion fails, retry that job against the same digest before clearing the version variable. Only authorize the newest stable version. Deploy by digest. Candidates never update floating tags. If only GitHub release creation fails, inspect the tag and any draft first. Rerun failed jobs while the verified artifact is retained (14 days). Never overwrite an existing version or rebuild a published tag. A corrected image needs a fresh version and revision.
