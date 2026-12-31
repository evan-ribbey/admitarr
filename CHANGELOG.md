# Changelog

## Unreleased

- Import Pocket ID artwork up to 10 MiB per file without a separate pixel cap. The dashboard and local files accept the same formats. SVGs are sandboxed, and animated images keep their frames.
- Updated Compose memory limits for large artwork. See [image formats and size](docs/BRANDING.md#image-formats-and-size) before upgrading.

## v0.2.0-rc.2

Pin `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.2` to test automatic Pocket ID branding. The stable image remains on v0.1.0.


- Set `ADMITARR_BRAND_FROM_POCKET_ID=true` to reuse the Pocket ID instance name, logo and background. Explicit environment settings and dashboard overrides still take priority.
- Admitarr refreshes public branding at startup and hourly without sending an API key. PNG and JPEG artwork must meet the existing image limits.
- Upgrading from RC1 requires no data migration. Forward the new setting to both the wizard and dashboard to enable sync. See the [RC2 upgrade guide](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.2/docs/RELEASE.md#testing-rc2).

## v0.2.0-rc.1

First public release candidate for guided onboarding. Pin `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.1` to test it. The stable `latest` channel stays on v0.1.0.

### Guest setup

- Explain passkeys, switching apps and common Jellyfin sign-in problems. Guests can confirm when they see their library.
- Customize the sign-in name, welcome text, step notes and artwork through **Guest experience** or environment variables.
- Show a shared invitation preview without including guest details or accepting the invitation.

### Administration and upgrade

- End all Admitarr dashboard sessions and pending OIDC sign-ins. Record administrative events without guest details or tokens.
- New-account invitations now default to four hours. Existing invitations retain their original deadlines.
- Expired records are pruned daily by default. Set `ADMITARR_PRUNE_INTERVAL=0` to keep manual cleanup.
- Back up your stack, create `data/branding` for UID 65532 and mount it read-only in the wizard. Keep your existing URLs, secrets and proxy settings. See the [RC1 upgrade guide](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.1/docs/RELEASE.md#testing-rc1).

## v0.1.0

First stable release of Admitarr, a self-hosted invitation wizard for Pocket ID, Jellyfin and Seerr.

- Invite an existing Pocket ID user or create a new account with group membership and a one-time sign-in link.
- Guide guests through passkeys, Jellyfin sign-in, TV pairing with Quick Connect and optional Seerr setup.
- Manage invitations from the CLI or a dashboard on a dedicated host or under `/admin`. Restrict dashboard access to a Pocket ID group.
- Keep Jellyfin observation private with an optional home relay. The guest and admin interfaces follow the system theme with light and dark overrides.

**Install** the Linux amd64 or arm64 image from `ghcr.io/evan-ribbey/admitarr:v0.1.0`. The standalone relay downloads are optional.

**Upgrading from RC8?** Back up the stopped stack, keep your project name, data, secrets, URLs and proxy routes, and update all services to the stable index digest. Existing invitations carry over.
