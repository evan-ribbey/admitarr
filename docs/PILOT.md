[Admitarr](../README.md) / [Docs](README.md) / Project

# Pilot checklist

Start with a disposable non-admin identity. Keep normal invitations paused until the real-device checks pass.

## Admin sign-in

Repeat on a dedicated hostname and at `/admin` on the guest host. Verify the callback and return path, then open an invitation at the guest root. Confirm that guest requests omit admin cookies.

With a disposable client and a dedicated admin group, test an allowed member, a non-member and declined groups consent. Verify that local key access fails in OIDC mode. Check that **Sign out** ends access, a removed member cannot sign back in, and restarting the console clears existing sessions. Keep callback parameters and tokens out of logs. Confirm that new users never receive the admin group.

In both login modes, let the session expire while a refresh is pending. Check that the response cannot reopen the dashboard or display a previous guest’s details.

## Rehearse locally

| Requirement | Value |
| --- | --- |
| Host | Isolated Linux environment, Go 1.25.5+, Python 3.10+, OpenSSL |
| Free loopback ports | 8484, 8485 and 8487 |
| Browser | Chromium via Playwright, or set `CHROMIUM_BIN` to an existing executable |

```sh
work=$(mktemp -d)
python3 -m venv "$work/venv"
"$work/venv/bin/python" -m pip install playwright==1.58.0
"$work/venv/bin/python" -m playwright install chromium
CGO_ENABLED=0 go build -o "$work/admitarr" ./cmd/admitarr
"$work/venv/bin/python" tests/pilot.py "$work/admitarr"
"$work/venv/bin/python" tests/admin.py "$work/admitarr"
```

The Verify browser job runs both the current issuer and the pinned v0.1.0 issuer. To check a direct upgrade locally, pass a second trusted binary to the same pilot. The older CLI issues the first provisioning link using the disposable Pocket ID service. The current build then opens the existing snapshot, redeems the link and runs the remaining browser checks. For example, from a checkout with the v0.1.0 tag and the tools above installed, run the following.

```sh
mkdir "$work/old"
git archive v0.1.0 | tar -x -C "$work/old"
(cd "$work/old" && CGO_ENABLED=0 go build -o "$work/previous" ./cmd/admitarr)
"$work/venv/bin/python" tests/pilot.py "$work/admitarr" "$work/previous"
```

<details>
<summary>What the browser rehearsal covers</summary>

- Provisioning, passkey checks, OIDC, two TV sessions and Seerr cookie and CSRF handling.
- Pocket ID and Jellyfin outages with manual controls still available, plus a failed Seerr request and retry.
- Lost responses, process restart, revocation, tab replacement and shared browser state.
- Blocked Pocket ID and Jellyfin tabs, TV input and Skip during checks, and interrupted Seerr connections.
- Stale dashboard tabs, username validation and guest settings edits that leave existing images in place.
- System, Light and Dark themes, tab synchronization and storage restrictions.
- Dashboard locking during a pending invitation, plus filtering and pagination with 1,001 simulated records.
- Layout and minimum control sizes at 320, 375, 768 and 1280 CSS pixels.
- Separate public and private Jellyfin test endpoints, evidence and sample secret checks.

The harness uses synthetic data, loopback services and a temporary CA. Only the disposable browser context relaxes certificate checks. Go clients validate the fixture certificate. No real guest accounts are involved.

</details>

### Rehearse a cold restore

Run `bash tests/restore.sh` with Go and GNU tar on Linux. It creates two disposable invitations, archives the directory, restores to a separate directory and revokes every restored record before creating a fresh invitation. It never starts a public listener. Repeat the [rollback procedure](RELEASE.md#upgrade-and-rollback) on the intended storage before deployment.

### Check the image

```sh
docker build -t admitarr:test .
bash tests/container.sh
```

This checks Compose layouts, the scratch layer, non-root execution, listeners and a temporary invitation. Use persistent local storage for real deployments.

### Test artwork and memory

On an isolated Linux runner with ports 8484 and 8487 free, run `python3 tests/artwork_load.py --image admitarr:test` after building the image. The containers share the host network and bind only to loopback. The test uses disposable data and the example memory limits (256 MiB wizard, 512 MiB dashboard). It saves three 10 MiB SVGs together three times with local defaults loaded, then verifies each revision through eight concurrent guest workers.

For a local binary, use `python3 tests/artwork_load.py --binary "$work/admitarr"`. This sets the same Go memory targets without enforcing container limits.

### Check the published candidate

Check the [Release run](https://github.com/evan-ribbey/admitarr/actions/workflows/release.yml) for the exact commit. On native Linux amd64 and arm64 runners, confirm the pulled digest, architecture, revision, non-root user, scratch layer and startup.

Rehearse upgrades with disposable invitations in unused, accepted and revoked states. Check progress after restarting and practice restoring a cold backup.

## Run a live pilot

- [ ] Record the build, previous image, proxy layout and versions of Pocket ID, Jellyfin, Jellyfin Web, Jellyfin Security, Seerr and TV clients.
- [ ] Use separate test data and a separate hostname. Prepare [rollback](RELEASE.md#upgrade-and-rollback).
- [ ] Check [provisioning](PROVISION.md), [observation](JELLYFIN.md), [TV pairing](TV.md) and the [Seerr helper](SEERR.md) where enabled.
- [ ] Confirm [logging controls](../SECURITY.md#operator-controls) before creating a link. Keep operator output, secrets and temporary directories out of ordinary backups.

Repeat on **iPhone Safari and a physical Android browser** with a fresh account per run. Use separate browser profiles for simultaneous guests. Record each result as passed, guided or failed. Apply automatic-check expectations only to enabled integrations. Test guided mode separately.

| Check | Expected result |
|---|---|
| Try each [color theme](README.md#appearance) | System follows a device change. Light and Dark persist after reload. Test the dashboard, wizard and Seerr helper, including keyboard focus and error text. |
| Use a keyboard and screen reader | Reach each control, hear step changes and error messages, and close the admin dialog without losing focus. |
| Preview, then accept the private link | Preview leaves it usable. The browser removes the fragment on load. A second browser gets only generic instructions while setup is unfinished. Verify no name, cookie or login code is returned. |
| Choose Next before detection, then Back | Earlier instructions reopen. Reload returns to the furthest saved step. Manual progress grants no access. |
| Block the new sign-in tab | Allow pop-ups, then retry setup in the original tab without accepting the invitation again. |
| Open Pocket ID and save a passkey | The wizard detects enrollment. Reload after opening Pocket ID and return to the original tab. A lost one-time link requires operator recovery. |
| Switch apps, lock the phone and return | The same session resumes. A new sign-in with the expected provider and account advances the wizard. Old or unrelated activity does not. |
| Approve the first TV, then disconnect it before library load | Approval alone leaves the wizard waiting or guided. Reconnect with a fresh code and open a title. |
| Type a new TV code while a check runs | The code and keyboard focus stay in place. **Skip TV setup** works during a check. |
| Close the Seerr tab before finishing | The wizard offers another attempt and a manual sign-in path. |
| Connect another physical TV | Both recognized clients appear in the list. Record any client requiring manual confirmation. |
| Interrupt the pilot proxy briefly during a check | After restoration, saved progress returns automatically or via Retry. No second account or invitation is created. |
| Use Seerr with a different account, then the matching one | Mismatch leaves step four pending. The matching session completes. Verify Seerr can open a title and the guest has the intended permissions. |
| Revoke the invitation and reload | Wizard access stops. Remove upstream sessions, accounts and outstanding login links separately. |

## Before inviting guests

1. Compare the [evidence labels](OPERATIONS.md#read-the-progress-report) with observed behavior. Check the guest’s actual permissions in each service.
2. Inspect a test backup and log destinations for credentials, invitation secrets, login codes, cookies, TV codes and Seerr secrets. Keep only redacted observations.
3. Remove disposable users, codes and sessions separately.

> [!CAUTION]
> Stop the pilot for a leak, wrong-account advance or duplicate account. Revoke exposed credentials at their source. Follow [recovery instructions](RELEASE.md#upgrade-and-rollback) before restoring state.
