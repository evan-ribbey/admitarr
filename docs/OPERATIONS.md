[Admitarr](../README.md) / [Docs](README.md) / Operations

# Operator reference

Use the [admin dashboard](ADMIN.md) for browser-based invitation management. The CLI also handles configuration checks and scheduled cleanup.

Run commands from the project directory in a private terminal. Use the [same Compose files](QUICKSTART.md#3-choose-one-proxy-layout) as the running wizard.

> [!IMPORTANT]
> `invite` is for someone who already has a Pocket ID account. The name is a label. If Jellyfin requires a group, confirm membership in Pocket ID before sign-in. The wizard never grants that access. [Compare invite and provision](PROVISION.md#does-the-guest-need-the-jellyfin-group).

## Check startup configuration

Run `docker compose logs --since 10m admitarr admitarr-admin` after recreating the containers. The wizard, dashboard and optional Seerr bridge report configuration at startup. No logging flag is required.

- **read** means the process looked up a nonempty variable. Look for **configuration validated** before the listener starts. The **Admitarr listening** message confirms the port was bound. Neither message confirms upstream connectivity.
- **empty** means Compose supplied a blank value. Optional fields use their normal fallback.
- **unused** lists nonempty `ADMITARR_` names the process did not read. Check spelling, the selected service and any feature prerequisites. Shared settings can appear here legitimately.
- **saved guest settings override** means the dashboard has a value for that field. Clear that field in Guest experience to use its environment default.

If storage startup fails, check the directory configured by `ADMITARR_DATA` (default `/data`) and its permissions. The error reports the failed operation without printing the directory path.

The diagnostics show variable names and feature modes. They omit raw values, key contents and secret filenames. If a name never appears, confirm Compose passes it to the right service. Editing `.env` alone does not update an existing container.

## Manage invitations

```bash
docker compose exec -T admitarr /admitarr invite "Alex"
docker compose exec admitarr /admitarr list
```

| Command after `/admitarr` | Purpose |
| --- | --- |
| `invite "Alex"` | Guide an existing Pocket ID user without a login code. |
| `invite "Alex" POCKET_UUID` | Check the specified account when the [reader](PROVISION.md#check-for-a-passkey) is enabled. |
| `invite -jellyfin-id JELLYFIN_UUID "Alex" POCKET_UUID` | Pin a verified [Jellyfin account](JELLYFIN.md). The Pocket ID UUID is optional. |
| `list` | Inspect link status, IDs, expiry, progress, observations and detected TV labels. |
| `revoke INVITATION_ID` | Delete the local invitation and stop wizard access. |
| `prune` | Count expired records without deleting them. |
| `prune --apply` | Remove expired records only. Suitable for a host schedule. |

Guest names can contain up to 80 characters. Omit leading or trailing spaces and control characters. For a new account, use the [one-shot provisioning command](PROVISION.md#generate-an-invitation).

## Lifetime and recovery

| Link | Lifetime | What happens on acceptance |
| --- | --- | --- |
| Existing Pocket ID account | 72 hours | A session starts in the guest’s browser. |
| Provisioned account | 4 hours by default in 0.2.0 (24 hours in 0.1.0), 1 minute to 72 hours | The same browser also receives the one-time Pocket ID handoff. |

Acceptance starts a browser session even if progress is still `0/4`. It does not extend the deadline. The same browser can resume saved progress until expiry, revocation or cookie loss. A guest who switches browsers can still use the original link for [instructions only](FAQ.md#recover-an-accepted-invitation) while setup is unfinished.

**Back** reviews earlier instructions without changing the saved step. **Next** and **Finish** advance manually. If the guest moves past Jellyfin before detection, TV and Seerr use manual instructions. Going back does not restart detection.

> [!WARNING]
> Revocation affects only Admitarr. Invalidate Pocket ID login codes, accounts and upstream sessions separately. [Restoring a snapshot](RELEASE.md#upgrade-and-rollback) can reactivate old links.

## Storage and retention

In 0.2, the wizard clears expired invitations every 24 hours by default. Older Compose files may still set the interval to zero. To opt in explicitly, set `ADMITARR_PRUNE_INTERVAL=24h` in the wizard environment and recreate the service. Both Compose bases pass this setting through. Use a Go duration of at least one minute. The first cleanup runs one interval after startup. Set `0` to disable it. Only expired local records are removed. Manage backups and upstream accounts separately.

The snapshot limit is **4 MiB**. Check `sudo stat -c %s data/state.json` before upgrading an existing installation. If already over the limit, back up and prune expired rows with the previous build before upgrading. Admitarr leaves space for active guests to accept their invitations and finish manually. It can decline a new invitation before the file reaches 4 MiB. Optional checks can fall back to manual instructions. If an older snapshot is already near the limit, clear expired invitations before retrying. A rejected write preserves the previous file.

Provisioning checks that local storage can fit the invitation before creating the Pocket ID user. Another write can consume that space. If account creation succeeds but invitation storage fails, [recover the existing account](PROVISION.md#recover-a-partial-setup).

The concurrency test covers 16 simultaneous guest workflows with eight status reads each on a temporary Linux filesystem. Real capacity varies with disk speed and directory size. Run one wizard per volume.

## Read the progress report

| Evidence | Meaning |
| --- | --- |
| `credential-present` | Pocket ID returned a registered credential. |
| `oidc-session` | Jellyfin Security and Jellyfin Web matched a fresh login. |
| `quickconnect-activity` | At least one TV session showed activity after approval. |
| `seerr-browser` | The browser reported a matching Jellyfin UUID in Seerr. |
| `manual` / `guest` / `skipped` | The guest advanced manually, confirmed in an older wizard or skipped an optional step. None proves sign-in. |

These are progress indicators. Access decisions belong to Pocket ID, Jellyfin and Seerr.

## Diagnose the running build

| Command | Checks |
| --- | --- |
| `doctor` | Distinct guest origins, snapshot read, temporary write and sync, cleanup interval and any configured Jellyfin observer |
| `doctor POCKET_UUID` | Also check the Pocket ID reader against that account |
| `healthcheck` | Local wizard listener on port 8484 |
| `admin-healthcheck` | Dashboard listener on port 8487 with the configured host and path. Run inside `admitarr-admin`. |
| `bridge-healthcheck` | Local listener on port 8485, run inside `admitarr-seerr` |
| `version` / `license` | Build information or embedded MIT license |

[Find a symptom](FAQ.md) · [Run a pilot](PILOT.md) · [Review security](../SECURITY.md)
