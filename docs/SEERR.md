[Admitarr](../README.md) / [Docs](README.md) / Integrations

# Seerr sign-in

Guests can sign in manually or use the optional helper. It checks for a matching Seerr session and offers Jellyfin Quick Connect when needed. It requires no Seerr API key and never copies the Jellyfin session cookie.

## Before enabling the helper

- Configure Seerr with Jellyfin and verify native Quick Connect.
- Review account creation and request permissions in Seerr. Pre-import guests if your policy requires it.
- Enable [Jellyfin sign-in detection](JELLYFIN.md). Manual confirmation at step two leaves Seerr in guided mode.
- Use distinct HTTPS origins without subpaths for the wizard, Jellyfin and Seerr.

## Start the helper

| Deployment | Action |
| --- | --- |
| Default host or bridge release | Enable `COMPOSE_PROFILES=seerr` and `ADMITARR_SEERR_BRIDGE=true` in `.env` after routing the helper. |
| Bridge source | Add `examples/bridge/compose.seerr.yaml` to your [Compose file selection](../examples/README.md#optional-overlays). Keep the observer settings. |

The helper has no data volume or keys. Its [theme preference](README.md#appearance) stays on the Seerr origin. With the default file it listens on `127.0.0.1:8485` on the host. With a bridge, the **Seerr proxy** must share its Docker network to reach `http://admitarr-seerr:8485`. For separate hosts, see [split deployments](NETWORKING.md#choose-the-ingress).

```bash
# Source builds. For a pinned release, pull first and replace --build with --no-build.
docker compose up -d --build --wait
docker compose exec -T admitarr /admitarr doctor
docker compose exec -T admitarr-seerr /admitarr bridge-healthcheck
```

## Route the helper

Reserve only `/onboard/`, `/onboard/connect.js` and `/onboard/style.css` on the **Seerr hostname**. Keep the default route, API and WebSockets pointed at Seerr.

For Nginx Proxy Manager, add this server-level block under **Advanced**. The block assumes a shared bridge network. A host-native proxy with the default template uses `http://127.0.0.1:8485` instead.

```nginx
location ~ ^/onboard/(?:connect\.js|style\.css)?$ {
    proxy_pass http://admitarr-seerr:8485;
    proxy_set_header Cookie "";
    proxy_set_header Authorization "";
    proxy_set_header X-Api-Key "";
    proxy_set_header X-XSRF-TOKEN "";
    proxy_hide_header Set-Cookie;
    proxy_cache off;
    access_log off;
}
```

> [!CAUTION]
> Seerr’s own `/api/v1/auth/jellyfin/quickconnect/check` query contains a temporary secret. Suppress query strings in every proxy and tracing layer. The block above protects only the helper assets.

Keep CSRF protection and host-only cookies enabled. The helper runs JavaScript on Seerr’s origin. Protect its routes and image as carefully as Seerr itself. No cross-origin API permissions are needed.

## Verify in a browser

| Starting state | Expected behavior |
| --- | --- |
| Matching Seerr account | **Connect Seerr** completes the check without a new approval. |
| Signed out | Choose **Approve in Jellyfin**, confirm the account and return to the Seerr tab. |
| Different account | The wizard stays on step four. Switch accounts manually before retrying. |
| Popup blocked or tab detached | Use **Sign in manually**. Keep browser security settings in place. |

Confirm Seerr opens in the same browser. Look for `seerr-browser` and a positive Seerr ID in [the operator listing](OPERATIONS.md). If the wrong account approved a new login, check Seerr itself. A session may already exist there.

<details>
<summary>Browser requests and session boundaries</summary>

Requests run in the Seerr tab. POST requests use the XSRF token when present. The helper does not read Jellyfin local storage or send cookies to Admitarr.

| Request under /api/v1/auth | Purpose |
|---|---|
| GET /me | Check for a signed-in user before initiating, before authenticating and after login |
| POST /jellyfin/quickconnect/initiate | Obtain a code and a temporary secret in memory |
| GET /jellyfin/quickconnect/check | Poll while visible and on return. Approval alone does not complete setup |
| POST /jellyfin/quickconnect/authenticate | Establish the Seerr browser session after approval |

- Both tabs check the exact message origin and window reference.
- A five-minute, single-use challenge binds the report to the wizard session and Seerr origin. The server checks the linked Jellyfin UUID against the observed account.
- Retry, returning to TV setup, skipping, manual confirmation or revocation ends the attempt.
- Guests control their browser. Treat reports as progress only. Revoking an invitation does not terminate a Seerr session.

</details>

## Disable the helper

Remove the overlay or disable the profile and bridge flag. Recreate the wizard, stop the helper and remove the three proxy routes. Leave the Seerr login and API routes intact.

[Seerr authentication routes](https://github.com/seerr-team/seerr/blob/v3.5.0/server/routes/auth.ts) · [Current user](https://docs.seerr.dev/api/get-logged-in-user/) · [Quick Connect status](https://docs.seerr.dev/api/check-quick-connect-authorization-status/)
