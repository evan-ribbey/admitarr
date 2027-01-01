# Security policy

## Supported versions

Security fixes target the latest stable release. Please also report issues in the current release candidate. Include the exact version or revision in your report. Older versions may require an upgrade to receive a fix.

## Reporting a problem

Use [private vulnerability reporting](https://github.com/evan-ribbey/admitarr/security/advisories/new) when available.

- Include the build revision, affected workflow, impact and a minimal reproduction using synthetic data.
- Remove links, QR codes, cookies, keys, passkeys, one-time codes, personal details, server names and raw logs.
- Keep sensitive reports out of public issues and pull requests. Invalidate exposed secrets at their source immediately.

## Protect invitations

> [!WARNING]
> Anyone who obtains an unused provisioning link can sign in to the new account. Deliver it privately, verify the recipient and keep the lifetime short.

Opening the page leaves the invitation unused. Choosing **Continue setup** accepts a fresh invitation.

| Signal | What it establishes |
| --- | --- |
| Passkey | A credential exists on the configured account. |
| Jellyfin | Server events correlate with a new session. |
| TV | A client reported activity. Playback is unverified. |
| Seerr or manual navigation | Browser-reported progress, which a guest can fabricate. |

Enforce authentication, permissions and approvals in the upstream services. Never grant administrator access through the onboarding group.

After acceptance, the original browser receives a host-only, secure, HTTP-only cookie that expires at the original deadline. Use separate browser profiles on shared devices. Revoke the invitation if the browser is lost.

For unfinished setup, Admitarr stores a separate hash of the link. Another browser with the full link can see generic instructions and public service URLs until expiry or revocation. It cannot retrieve a login code, identity or saved progress. Provisioned guides require the original Pocket ID origin. New completions clear this hash. Prune expired records to remove leftover data.

## Operator controls

- **Dashboard** — Prefer a dedicated private hostname. A [shared path](docs/ADMIN.md#shared-hostname) allows guest-site scripts to make same-origin admin requests. Forward only the designated hostname or prefix to port 8487.
- **Admin access** — Use [Pocket ID group restrictions](docs/ADMIN.md#pocket-id-sign-in) on HTTPS or a separate local key. [Web provisioning](docs/ADMIN.md#enable-provisioning) keeps an operator key mounted for the life of the dashboard.
- **Proxy** — Keep other applications on distinct HTTPS origins. Disable caching and script injection. Forward only the [three Seerr paths](docs/SEERR.md#route-the-helper) to the helper and strip cookies and authorization headers on those requests.
- **Logs** — Exclude bodies, invitation URLs, cookies, authorization headers, Pocket ID login paths, OIDC callback queries and Seerr query strings.
- **Keys** — Isolate the one-shot operator. Mount reader credentials only on the wizard. Keep the native Jellyfin key at home with the [optional relay](docs/RELAY.md).
- **Storage** — Protect the local volume and backups. Snapshots contain names, identifiers, progress, session hashes and encrypted pending login codes. Review [automatic pruning](docs/OPERATIONS.md#manage-invitations) and keep the branding directory read-only for the wizard. Retire old backups separately.
- **Revocation** — `revoke ID` stops wizard access. Invalidate upstream codes and sessions separately. Follow the [restore procedure](docs/RELEASE.md#upgrade-and-rollback) before restarting with old data.

### Request limits

Apply per-client limits at the edge for both the wizard and dashboard, including sign-in. The following limits apply to the **guest API**. The wizard ignores forwarded addresses and resets its in-memory limits on restart.

| Scope | Burst | Refill |
| --- | ---: | --- |
| Redemptions | 12 | 1 every 2 seconds |
| Other API calls | 60 | 20 per second |
| Hashed cookie bucket | 12 | 1 per second |

Buckets can be shared. Up to 16 API requests run concurrently. Rate and concurrency responses include `Retry-After`.

## Private Jellyfin observation

The [Tailscale configuration](docs/NETWORKING.md) pins the observer destination. Restrict egress and tailnet permissions separately. The relay exposes only three reads, but its responses still contain sensitive user, device, session and sign-in data. Keep it off public tunnels. Review existing public Jellyfin routes separately.
