[Admitarr](../README.md) / Documentation

# Documentation

**New here?** Follow the [quick start](QUICKSTART.md) to send one invitation without configuring any API keys.

## Choose your setup

| I want to… | Start here |
| --- | --- |
| Customize guest instructions and invitation previews | [Guest experience](BRANDING.md) · v0.2.0-rc.1 |
| Manage invitations and choose a dashboard URL | [Admin console](ADMIN.md) |
| Run behind a reverse proxy or host tunnel | [Docker Compose quick start](QUICKSTART.md) |
| Publish the wizard on a VPS and keep API reads private | [Cloudflare Tunnel and Tailscale](NETWORKING.md) |
| Keep the Jellyfin key on a Windows or Linux server | [Home relay](RELAY.md) |
| Deploy a specific container version | [Komodo and GHCR](RELEASE.md) |

## Guide a guest

[Share the guest walkthrough](GUEST.md) with the person setting up their devices. If the guest cannot access this repository, include the instructions in your private message.

| Integration | Setup | Automatic progress |
| --- | --- | --- |
| Pocket ID | [Create a user](PROVISION.md) · [Enable the reader](PROVISION.md#check-for-a-passkey) | Credential present |
| Jellyfin | [Configure the observer](JELLYFIN.md) | Fresh OIDC sign-in and browser session |
| TV | [Use Quick Connect](TV.md) | Approval and later TV activity |
| Seerr | [Add the sign-in helper](SEERR.md) | Browser reports a matching Jellyfin account |

## Appearance

The wizard, dashboard and Seerr helper follow the device’s **System** theme by default. Choose **Light** or **Dark** to override it. Selecting **System** clears the override.

The preference stays in the browser when local storage is available. Tabs on the same origin share it, including the wizard and a dashboard at `/admin`. A dedicated admin hostname and the Seerr helper each have their own preference.

## Operate and maintain

- **[Architecture](PLAN.md)** — Processes, ports, secrets and where invitation data lives.
- **[Operator reference](OPERATIONS.md)** — CLI commands, expiry, cleanup and evidence labels.
- **[Troubleshooting](FAQ.md)** — Find the first failed step and recover safely.
- **[Security policy](../SECURITY.md)** — Credentials, proxy logging, request limits and reports.
- **[Pilot tests](PILOT.md)** — Rehearse locally and verify your real devices.
- **[Release and rollback](RELEASE.md#upgrade-and-rollback)** — Protect state during an upgrade.

<details>
<summary>Project development</summary>

[Roadmap](../ROADMAP.md) · [Contributing](../CONTRIBUTING.md) · [Publication checklist](PUBLIC.md) · [License](../LICENSE)

</details>
