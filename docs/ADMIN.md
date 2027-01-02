[Admitarr](../README.md) / [Docs](README.md) / Operations

# Admin dashboard

Create invitations, review progress and revoke wizard access in a browser. The dashboard and [CLI](OPERATIONS.md) use the same invitation records. The guest wizard keeps its own listener and has no admin routes.

![Sample invitation list with progress and expiry dates](assets/dashboard.jpg)

| To… | Choose… |
| --- | --- |
| Adjust guest wording, images and link previews | [Guest experience](BRANDING.md) · 0.2 |
| Guide an existing user | **New invitation → Existing account**. Check any required Jellyfin group membership in Pocket ID first. |
| Add a new user | [Enable provisioning](#enable-provisioning), then choose **Create a new account**. |
| See how far someone got | **Refresh**, search for their name or invitation ID and select the row. |
| End wizard access | **Revoke invitation**. Remove access to upstream services separately. |
| Remove expired records | Review **Expired**, then **Clear expired**. This includes records outside the search results. |

**Finished** means the guest reached the end of the guide. Check [how they advanced](OPERATIONS.md#read-the-progress-report) before troubleshooting a service.

## Ending dashboard access

In 0.2, remove the departing administrator from the Pocket ID group, then choose **Sign out all admins → Sign out everyone**. This invalidates all local dashboard sessions and pending sign-ins on this instance, including yours. It leaves guest sessions and Pocket ID sessions alone. Other tabs may display old information until their next request. Requests already authorized may finish. Restart the admin service if you cannot sign in. For local-key deployments, rotate the key and recreate the admin container instead.

The admin service writes audit events to standard error for OIDC callbacks, sign-outs, invitation creation, provisioning, revocation, cleanup and branding saves. Inspect them with `docker compose logs admitarr-admin`. Events contain a timestamp, authentication mode, action, outcome and HTTP status. They omit identities, client addresses, links, request bodies and credentials. They cannot identify which individual performed an action. Restrict log access and retention separately.

## Dashboard URL

The [default Compose file](../examples/compose.yaml) starts the wizard on `127.0.0.1:8484` and the dashboard on `127.0.0.1:8487`. Choose one layout. For HTTPS, set `ADMITARR_ADMIN_ORIGIN` to the scheme, hostname and optional port. Put the path in its own setting.

| Layout | `ADMITARR_ADMIN_ORIGIN` | `ADMITARR_ADMIN_BASE_PATH` |
| --- | --- | --- |
| [Local key over SSH](#start-the-dashboard) | Unset | Unset |
| [Dedicated HTTPS host](#private-https-instead-of-ssh) | `https://admin.example.com` | Unset |
| [Shared HTTPS host](#shared-hostname) | `https://welcome.example.com` | `/admin` |

Both HTTPS layouts support a local key or [Pocket ID sign-in](#pocket-id-sign-in). Choose Pocket ID for group-based access.

### Shared hostname

For an existing wizard at `https://welcome.example.com`, use these settings in `.env`.

```dotenv
ADMITARR_URL=https://welcome.example.com
ADMITARR_ADMIN_ORIGIN=https://welcome.example.com
ADMITARR_ADMIN_BASE_PATH=/admin
```

1. Check your local `compose.yaml`. The admin service needs `ADMITARR_ADMIN_BASE_PATH: ${ADMITARR_ADMIN_BASE_PATH:-}` under `services.admitarr-admin.environment`. Older stacks can [merge the current service](#start-the-dashboard).
2. [Forward the dashboard path](NETWORKING.md#route-the-dashboard) to port 8487 **before** the guest rule for 8484. Keep the prefix intact. Existing guest links stay at the root.
3. If using Pocket ID, register the shared callback below. Once the dashboard is running, open `https://welcome.example.com/admin`. It redirects to `/admin/`.

A shared origin requires a non-root path. Use slash-separated segments of letters, digits, underscores or hyphens. The first segment cannot be `api`, `assets` or `healthz`. Update the proxy and callback whenever you change the path.

> [!WARNING]
> A dedicated hostname provides stronger browser isolation. The shared dashboard scopes its login cookies to `/admin/`, but scripts on the guest site can still make authenticated requests there. The guest cookie also reaches the dashboard, which ignores it. Only share an origin with trusted content. Restrict dashboard access at the proxy.

## Pocket ID sign-in

1. Create a dedicated group such as **admitarr-admins**. Add only trusted administrators. Keep the group used for [new guests](PROVISION.md) separate.
2. Register **Admitarr Admin** as a confidential web client. Under **Access → Allowed groups**, choose only the admin group. Register **one** callback matching the exact origin, port and path.

   | Example | Callback |
   | --- | --- |
   | Dedicated | `https://admin.example.com/oidc/callback` |
   | Shared | `https://welcome.example.com/admin/oidc/callback` |

3. Store the client secret alone in `./secrets/admin-oidc`, readable only by the service account, UID 65532. Sign-in needs no Pocket ID API key.
4. Add the client ID and case-sensitive **group name** to `.env`. The name can differ from both the display label and the group UUID. Keep your existing `ADMITARR_POCKET` issuer and [dashboard URL settings](#dashboard-url).

   ```dotenv
   ADMITARR_ADMIN_OIDC_CLIENT_ID=replace-with-client-id
   ADMITARR_ADMIN_OIDC_GROUP=admitarr-admins
   ```

5. [Start the dashboard](#start-the-dashboard) and choose **Sign in with Pocket ID**. Grant the groups scope. Test a member and a non-member in separate browser profiles. Confirm **Sign out** ends dashboard access.

The client ID selects the OIDC secret mount in Compose. Native deployments set `ADMITARR_ADMIN_OIDC_SECRET_FILE` directly. Partial OIDC settings prevent startup. A failed login never falls back to an admin key.

<details>
<summary>Group checks, session lifetime and compatibility</summary>

The dashboard requests `openid groups` and checks membership at sign-in. All members have the same privileges. New-account creation requires [web provisioning](#enable-provisioning).

The server keeps sessions in memory for 15 minutes or until the ID token expires, whichever comes first. A secure, HTTP-only cookie survives page reloads. **Sign out** ends the current Admitarr session across tabs in that browser. An expired or restored tab locks its own view without signing out a newer session. Pocket ID may remain signed in. After removing an admin, restart `admitarr-admin` to end all dashboard sessions immediately.

The client uses [Pocket ID discovery](https://pocket-id.org/docs/reference/oidc), authorization code with S256 PKCE, `client_secret_post` and RS256 with exponent 65537. Discovery endpoints must share the HTTPS issuer origin. Check [scopes and claims](https://pocket-id.org/docs/guides/scopes-and-claims), TLS trust and clock synchronization if sign-in fails.

</details>

## Start the dashboard

The dashboard and wizard should run the same source build or pinned image. For [upgrades](RELEASE.md#upgrade-and-rollback), back up the stopped stack and compare the [host example](../examples/compose.yaml) with your Git-ignored `compose.yaml`. Keep your project name, data path, runtime settings and observer overlays. If the base already includes `admitarr-admin`, remove the [compatibility overlay](../examples/compose.admin.yaml) from the file list.

**Local key only.** Skip this step for Pocket ID or if you generated a key in the [quick start](QUICKSTART.md). Run once from the project root.

```bash
mkdir -p -m 0700 secrets
( umask 077; set -C; openssl rand -hex 32 > secrets/admin ) &&
  sudo chown 65532:65532 secrets/admin
```

Use your normal Compose files for every command. For a source build, add `--build` to the startup command when updating. For image updates, follow the [upgrade guide](RELEASE.md#upgrade-and-rollback).

```bash
docker compose config --quiet
docker compose up -d --wait
docker compose ps
```

Compose checks the dashboard directly on loopback, including its configured host and path. This check does not contact Pocket ID or test your external proxy. To enable it in an existing stack, replace `healthcheck: {disable: true}` under `admitarr-admin` with the block from the current example. Restore the old setting if rolling back to RC7 or earlier.

## Open the dashboard

For HTTPS, open the [configured URL](#dashboard-url). To use the default local key, run this on your computer with your own SSH user and server.

```bash
ssh -N -L 127.0.0.1:8487:127.0.0.1:8487 user@vps
```

Keep the connection open and visit `http://127.0.0.1:8487` in your browser. Use the exact address including the port. Retrieve the key with `sudo cat secrets/admin` in a private terminal on the VPS. Paste it into the dashboard and clear your clipboard.

The [theme](README.md#appearance) follows the system unless you select light or dark.

## Private HTTPS instead of SSH

Set `ADMITARR_ADMIN_ORIGIN=https://your-vps.example-tailnet.ts.net:9443` with your actual tailnet hostname and port. Leave the base path unset for the root dashboard. If using OIDC, register the callback at this origin. Recreate the admin service.

Use Tailscale Serve or a trusted private proxy to forward the origin to `http://127.0.0.1:8487`. Restrict access to administrators in your tailnet policy. Keep this private listener out of public tunnels.

For any HTTPS layout, preserve the external Host including port, Origin, cookies and callback query. Disable caching, script injection and logging of authorization headers, request bodies and callback queries. Keep untrusted applications off the same hostname. Cookies can cross ports.

## Enable provisioning

The dashboard can guide existing users without a Pocket ID API key. To create accounts, [prepare the operator credential and guest group](PROVISION.md#prepare-the-credentials). With the default host file, put the write key in `./secrets/operator`, readable by UID 65532. Set these two values in `.env`, replacing the example UUID with the non-admin guest group. This group is separate from the group allowed to use the dashboard.

```dotenv
ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator
ADMITARR_POCKET_GROUP_ID=10000000-0000-0000-0000-000000000001
```

The file path enables dashboard provisioning. The group UUID alone still supports CLI-only use.

<details>
<summary>Bridge or older host file with a dashboard</summary>

Use the overlay instead of the new file setting. Download it into your stack directory if needed.

```sh
mkdir -p examples
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.admin-provision.yaml -o examples/compose.admin-provision.yaml
```

For a single base file, add this to `.env`. If you already use overlays, append `:examples/compose.admin-provision.yaml` to your existing `COMPOSE_FILE` value.

```dotenv
COMPOSE_FILE=compose.yaml:examples/compose.admin-provision.yaml
```

</details>

Run `docker compose config --quiet`, then `docker compose up -d --wait admitarr-admin`. This keeps the operator credential mounted while the dashboard runs. Every dashboard admin can create users in the configured group. To disable it, clear `ADMITARR_ADMIN_PROVISION_FILE` (or remove the legacy overlay) and recreate the dashboard. For shorter exposure, use the [one-shot operator](PROVISION.md#generate-an-invitation).

## Recovery and limits

- **Lost link.** Copy the link before closing the dialog. If delivery fails, inspect the invitation and Pocket ID account before [issuing a replacement](FAQ.md#recover-an-accepted-invitation). Never provision the same person twice.
- **OIDC lockout.** Check group membership and client settings first. To deliberately restore key access, prepare a new key, remove the admin OIDC settings and recreate the dashboard. For default SSH access, also clear the origin and base path. Run only one dashboard.
- **Local key rotation.** Reloading the page or leaving it idle for 15 minutes clears the key from the tab. To invalidate a copied key, replace the file and recreate the service.
- **Storage.** Stop the dashboard, wizard and any one-shot operator before [backups](RELEASE.md#upgrade-and-rollback). Use the CLI or Compose for service configuration and diagnostics.

## Resource use

The dashboard shares the wizard’s image and local snapshot. The Compose example allows up to 512 MiB and half a CPU to accommodate large artwork uploads. The browser loads invitation summaries at unlock, on **Refresh** and after a change. Search and filtering run locally. It renders up to 25 rows at once and does not poll.
