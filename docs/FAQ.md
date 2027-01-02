[Admitarr](../README.md) / [Docs](README.md) / Operations

# Troubleshooting

Start in the deployment directory. Use the same Compose files as the running service.

```bash
docker compose ps
docker compose exec -T admitarr /admitarr doctor
docker compose exec -T admitarr /admitarr list
```

Keep the output private. Remove personal details, identifiers, credentials and links from reports.

## The wizard won’t open

| Symptom | Check first |
| --- | --- |
| Proxy returns 502 | Use `admitarr:8484` on a shared Docker network or `127.0.0.1:8484` with the [default host layout](QUICKSTART.md#3-choose-one-proxy-layout). |
| Page loads but acceptance fails | Compare the browser’s exact HTTPS origin with `ADMITARR_URL`. Preserve `Origin` and bypass edge caching and script rewriting. |
| Too many attempts | Wait for the retry interval. Avoid repeatedly accepting the same link. |
| Invitation unavailable | Open the original link in the browser profile used for acceptance. Confirm the entire link was delivered, including its fragment. Check expiry and revocation privately. |
| Have an invitation? | Open the entire invitation from the original message. The plain homepage cannot accept a new invitation. |
| Reopen your invitation | Try the full original link in the profile that accepted it. See [recovery options](#recover-an-accepted-invitation). |
| Setup changed in another tab | Continue in the latest tab. Use separate browser profiles for different guests. |

### Recover an accepted invitation

1. Try the original browser profile, including the in-app browser if a message opened there. The wizard checks whether the original invitation matches the active browser session.
2. Check `admitarr list` privately. A guest can have `progress=0/4` even after using the link. Look for `link=unused`, `link=accepted` or `link=expired`. If the record is missing after an upgrade, check the data mount before creating anything.
3. Guests who lose the cookie can reopen the full link and choose **Continue setup** for instructions without saving progress. This works for unfinished, unexpired invitations where Admitarr saved a recovery hash at acceptance. Some early pilot builds did not save one.
4. If the guest needs a new saved session, verify the guest and revoke the old record by ID. Send a fresh [existing-account invitation](OPERATIONS.md) with the same verified account IDs where applicable. Recover any lost [Pocket ID handoff](PROVISION.md#recover-a-partial-setup) separately. Do not provision a duplicate account.

## The dashboard won’t open

| Symptom | Check first |
| --- | --- |
| `/admin` returns 404 or reaches the wizard | Place the [admin path rule](NETWORKING.md#route-the-dashboard) above the pathless guest rule and preserve the prefix. |
| Access denied or a callback error | Compare the exact [Pocket ID callback](ADMIN.md#pocket-id-sign-in), group name, client settings and consent for the groups scope. |
| Key form appears instead of Pocket ID | Confirm the running admin service receives the OIDC client ID. Compare the local Compose service with the [current example](../examples/compose.yaml), then recreate it. |
| Dashboard unreachable from a Docker proxy | The dashboard binds to host loopback. Use a host proxy or [SSH forwarding](ADMIN.md#open-the-dashboard). |
| New-account option unavailable | Check the [admin provisioning settings](ADMIN.md#enable-provisioning) and non-admin group UUID. A guest reader key cannot create users. |
| Theme resets after reloading | Check local storage permissions. [Theme choices](README.md#appearance) are local to each browser and origin. |

## The guest is stuck

**Still need a passkey?** Choose **Back** to return to Pocket ID. Existing users can try **Other ways to sign in → Email me a login code** if allowed by the server and account settings. Finish in the original Pocket ID tab if it is still open. If you lost a one-time sign-in link and cannot sign in, contact your host.

**Pocket ID works but Jellyfin denies access** — Check the OIDC client’s allowed groups and Jellyfin Security’s policy. Add the existing account to any required group in Pocket ID and retry sign-in. An [Admitarr invitation](PROVISION.md#does-the-guest-need-the-jellyfin-group) alone cannot grant access.

<details>
<summary><strong>Pocket ID account created but no usable link</strong></summary>

Inspect the user UUID reported by the operator. Check group membership and outstanding login codes before doing anything else. Avoid another provisioning attempt. Follow [account recovery](PROVISION.md#recover-a-partial-setup).

</details>

<details>
<summary><strong>Passkey saved but setup is still waiting</strong></summary>

Run `docker compose exec -T admitarr /admitarr doctor POCKET_UUID`. Check the exact account UUID, reader key permissions and TLS trust. Return to the original tab and select **Check passkey**.

</details>

<details>
<summary><strong>Jellyfin opened but sign-in was not detected</strong></summary>

A session that already existed when the wizard started won’t count. Confirm the library manually, or test a fresh sign-in after reaching step two. Check the [provider ID, account mapping and API routes](JELLYFIN.md).

</details>

<details>
<summary><strong>TV approval succeeded but setup did not advance</strong></summary>

Open the TV library and return to the wizard. If the review page does not open, expand **Can’t open Quick Connect?** and follow the manual steps. Approval alone cannot confirm TV activity. Use **My TV is connected** when appropriate. [TV detection](TV.md) requires a matched sign-in and an identifiable client.

</details>

<details>
<summary><strong>Seerr opens the wrong account or no popup appears</strong></summary>

Switch accounts in Seerr and retry. For blocked popups or detached tabs, use **Sign in manually**. Check the [three proxy routes](SEERR.md#route-the-helper) before changing browser settings. Keep CSRF protection enabled.

</details>

## The private observer is offline

| Symptom | Next action |
| --- | --- |
| Host works, container fails | Check the [container route](NETWORKING.md#verify-the-private-route), Docker forwarding and tailnet policy. |
| Relay returns 401 | Verify the wizard and relay share the same relay token. |
| Relay returns 502 | Check the home Jellyfin URL, native key, plugin permissions and TLS trust. |
| Observer unavailable | Continue with guest confirmation. Keep the private route configured to avoid sending a key to the public host. |

For a possible credential leak, follow [the security policy](../SECURITY.md).
