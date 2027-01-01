[Admitarr](../README.md) / [Docs](README.md) / Deployment

# Komodo and GHCR

The [host example](../examples/compose.yaml) and [bridge release example](../examples/bridge/compose.release.yaml) pull the public GHCR image. No registry login or local build is required.

[Install](QUICKSTART.md) · [Upgrade and rollback](#upgrade-and-rollback) · [Earlier installations](#earlier-installations) · [Verify downloads](#verify-release-assets)

## Deploy

For Komodo, use the stack directory containing your local `compose.yaml`, `.env`, secrets and data. Disable source builds. Keep the same Compose project name, profiles and [overlay order](../examples/README.md#optional-overlays) on every deployment.

| Image reference | When to use it |
| --- | --- |
| `ghcr.io/evan-ribbey/admitarr:latest` | Default. Pull the newest stable release when you deploy. |
| `ghcr.io/evan-ribbey/admitarr:0.1` | Stay on the 0.1 release line. |
| `ghcr.io/evan-ribbey/admitarr:v0.1.0` | Stay on one release until you change the tag. |

To pin a version, change `image` under `x-runtime` and in any separate dashboard overlay. For an immutable reference, use the full `ghcr.io/evan-ribbey/admitarr@sha256:…` value from the release notes. Keep every service on the same image.

### Start and confirm

```bash
docker compose config --quiet
docker compose up -d --pull always --wait
docker compose exec -T admitarr /admitarr version
docker compose exec -T admitarr /admitarr doctor
```

Check the reported version against the [release notes](https://github.com/evan-ribbey/admitarr/releases). Test a disposable invitation and, if enabled, the [Seerr helper](SEERR.md#start-the-helper).

## Testing RC3

RC3 is a prerelease. The default `:latest` image stays on the stable release.

### From RC2

1. [Back up the stopped stack](#before-replacing-containers), including `data/branding/`. Keep your existing `.env`, secrets, mounts and proxy routes. Invitations need no migration.
2. Set `x-runtime.image` to `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.3`. Update any separate dashboard or helper image pins too.
3. Match the [Compose example](../examples/compose.yaml) for larger images. Set `mem_limit` on each service and `GOMEMLIMIT` under its `environment`.

   | Service | `mem_limit` | `GOMEMLIMIT` |
   | --- | --- | --- |
   | `admitarr` | `256m` | `176MiB` |
   | `admitarr-admin` | `512m` | `360MiB` |

4. Run `docker compose --profile operator config --images` to check the pins. [Start and confirm](#start-and-confirm), reload the dashboard, then check the welcome page and a disposable invitation.

If [Pocket ID branding](BRANDING.md#reuse-pocket-id-branding) was already enabled, it will pick up supported artwork automatically. Dashboard and environment overrides still win. Review the [rollback note](#if-something-fails) before uploading new images.

**Coming from RC1?** Follow the same steps. To enable sync, add `ADMITARR_BRAND_FROM_POCKET_ID: "${ADMITARR_BRAND_FROM_POCKET_ID:-false}"` to the shared `x-brand` mapping or the environment of both services. Set `ADMITARR_BRAND_FROM_POCKET_ID=true` in `.env`.

### From stable or an earlier development build

Use the existing stack directory, Compose project and enabled profiles. Keep your current `.env`, `secrets/`, service URLs and local overrides.

1. [Back up the stopped stack](#before-replacing-containers), including a private copy of your Compose files and environment.
2. Run `sudo install -d -o 65532 -g 65532 -m 0700 data/branding`. If upgrading a development build, also [move existing overrides](BRANDING.md#upgrading-an-existing-stack).
3. Edit the shared `x-runtime.image` in your local Compose file to `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.3`. Update any independent image references too. Under the wizard’s volumes, keep `./data:/data` and add `./data/branding:/data/branding:ro`. The dashboard retains writable access via `./data:/data`.
4. Apply the [memory limits above](#from-rc2) and compare the [host example](../examples/compose.yaml) for the new environment defaults. The dashboard editor works without the optional branding variables. Older Compose files can default cleanup to zero. Set `ADMITARR_PRUNE_INTERVAL=24h` to explicitly enable daily cleanup.
5. Verify `docker compose --profile operator config --images`, then [start and confirm](#start-and-confirm). Test both the wizard and dashboard before issuing a real invitation. The `rc` alias tracks future candidates. Use the exact version to stay on RC3.

## Upgrade and rollback

**Before upgrading to 0.2.0**, prepare the [branding directory and read-only mount](BRANDING.md#upgrading-an-existing-stack). Check the [cleanup interval](OPERATIONS.md) if you need to retain expired records.

> [!WARNING]
> An old snapshot can reactivate revoked invitations and sessions. Never serve restored data before invalidating old records.

Check the [4 MiB storage limit](OPERATIONS.md#storage-and-retention) before switching versions. Pilot releases use snapshot version 1.

### Before replacing containers

- [ ] Record the running version with `docker compose exec -T admitarr /admitarr version`. Keep the previous image, configuration and secret references. A floating tag can change. For a source build, keep the old image and stack definition.
- [ ] Pause invitations and provisioning. To shorten downtime, you can run `docker compose pull` before stopping the stack.
- [ ] Let any operator finish and run `docker compose stop` before copying state. Back up the entire local data directory to protected storage outside the project. Preserve ownership and modes.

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

With `:latest`, run the following command after backup. Compose pulls the stable image and recreates changed services. If you pinned a version, update the reference first.

```sh
docker compose up -d --pull always --wait
```

If you already pulled the image before stopping, use `--pull never` instead. [Confirm the running version and health](#start-and-confirm) before issuing invitations.

### If something fails

**Rolling back to RC2 after changing artwork?** RC2 may reject the newer image formats, larger files or a larger settings file. Stop both services. Restore your RC2 environment and the backed-up `data/branding/` directory if needed. Keep the current `data/state.json` when only artwork is affected. Automatically synced Pocket ID artwork lives in memory and needs no restore.

1. Stop all writers. Restore your previous configuration and profiles. Pin the previous version tag or digest explicitly.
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

### Moving from the original v0.1.0 host example

Save a private copy of your old files and check which overlays you use. You can keep the old host configuration and edit it in place, or adapt the [current host example](../examples/compose.yaml). Use the [0.2 upgrade steps](#from-stable-or-an-earlier-development-build) for the branding mount and memory limits. An image pull alone cannot update a local Compose file.

If switching to the current host example, move the following options into `.env` **only if already enabled**. Remove the corresponding overlay from your deployment command or stack configuration once you have checked the replacement. The bridge layout still uses overlays.

| Existing configuration | Equivalent in the current host example |
| --- | --- |
| `compose.tailscale.yaml` | Set `ADMITARR_TAILSCALE_FILE=./secrets/observer`. Keep the Jellyfin API URL, destination IP and provider ID. |
| `compose.admin-provision.yaml` | Set `ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator`. Keep the non-admin Pocket ID group UUID. Leave the file setting empty for CLI-only provisioning. |
| Expired invitations retained until manual cleanup | Set `ADMITARR_PRUNE_INTERVAL=0` to preserve this behavior. The new default removes expired records every 24 hours. |

Keep any custom secret paths. Check the resolved configuration privately before starting. The observer credential belongs on the wizard, and the operator credential belongs only on the one-shot operator and optionally the dashboard.

### Replacing the retired image reference

Your local `compose.yaml` is ignored by Git. Edit it in place to preserve custom settings. Replace `build: .` or the digest-based image line under `x-runtime` with the following line, retaining the other runtime settings.

```yaml
x-runtime: &runtime
  image: ghcr.io/evan-ribbey/admitarr:latest
```

Update any separate service or overlay that specifies its own image. Once no active file references `ADMITARR_DIGEST`, remove it from `.env`. Keep the project name, data directory, secrets, URLs, profiles and proxy routes. Check `docker compose config --images` and follow [upgrade and rollback](#upgrade-and-rollback).

## Verify release assets

The signed v0.1.0 metadata records the retired launch package. Pull `ghcr.io/evan-ribbey/admitarr` using the verified index digest below. If you use the v0.1.0 Compose templates, replace the old image name in each service and keep the digest unchanged.

This optional check uses a separate source checkout. You can install and upgrade without Git.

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

Compare the 64 hex digits with the index digest in the release notes. Stop on any mismatch.

| File | Purpose |
| --- | --- |
| `image.json` | GHCR index digest, platform digests, builder and revision |
| `admitarr-relay-*` | Optional standalone relay for Linux or Windows on AMD64 and ARM64 |
| `admitarr.cdx.json` | CycloneDX inventory of the six executables, Go standard library and wizard trust bundle |
| `provenance.json` | Unsigned build record linking the source, run, index and assets |
| `SHA256SUMS` | SHA-256 checksums of the other release assets |

Checksums detect changed downloads. Verify the source of the checksums independently. Private builds do not create public transparency records. Public releases require GitHub attestations for the assets and image digest.

## Publish

**Subsequent releases are disabled by default.** After the [publication checks](PUBLIC.md), separately approve repository and package visibility. Protect `v*` tags, restrict package writes and set the repository variable `ADMITARR_PUBLIC_VERSION` to one exact version such as `v0.2.0-rc.3` or `v0.2.0`. For a candidate, set the variable before merging the reviewed PR that updates `VERSION` and the changelog heading. The **Tag release candidate** workflow creates the matching tag once on protected main and dispatches **Release** on that tag. You can also run **Tag release candidate** manually on main if the tag does not exist. For a stable release, push the matching protected tag at the reviewed commit with the same `VERSION` and changelog heading. Clear the variable after release. Public builds require the package to already be public. Neither workflow changes visibility.

| Tag | Purpose |
| --- | --- |
| `build-RUN-ATTEMPT-ARCH` | Per-architecture staging image |
| `ghcr.io/evan-ribbey/admitarr:VERSION` | Versioned index |
| `ghcr.io/evan-ribbey/admitarr:sha-COMMIT` | Index for the exact revision |

The public workflow marks candidates as GitHub prereleases with `--latest=false`. Candidates move only the `rc` alias. Stable releases move the major.minor and `latest` aliases. Both channels promote the verified digest only after native checks, attestations and release download verification succeed. If only promotion fails, retry that job against the same digest before clearing the version variable. Authorize only the newest version for each channel. Use a versioned tag for reproducible candidate testing. If only GitHub release creation fails, inspect the tag and any draft first. Rerun failed jobs while the verified artifact is retained (14 days). Never overwrite an existing version or rebuild a published tag. A corrected image needs a fresh version and revision.
