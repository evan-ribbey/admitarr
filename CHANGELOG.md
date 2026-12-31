# Changelog

## Unreleased

- Publish protected public candidates as prereleases. Only stable releases move the stable image aliases.
- End all dashboard OIDC sessions and pending sign-ins. Record admin events without guest details or tokens.
- Default new-account invitations to four hours and prune expired invitations daily. Set `ADMITARR_PRUNE_INTERVAL=0` for manual cleanup.
- Revalidate persisted branding and mount it read-only for guests. [Prepare the directory before upgrading](docs/BRANDING.md#upgrading-an-existing-stack).

- Explain passkeys, browser handoffs and common Jellyfin sign-in problems. Guests can confirm when they see their library.
- Customize the wizard name, sign-in provider, welcome text, step notes and artwork in the dashboard or environment.
- Supply a public link preview without revealing guest details or accepting invitations.

## v0.1.0

First stable release of Admitarr, a self-hosted invitation wizard for Pocket ID, Jellyfin and Seerr.

- Invite an existing Pocket ID user or create a new account with group membership and a one-time sign-in link.
- Guide guests through passkeys, Jellyfin sign-in, TV pairing with Quick Connect and optional Seerr setup.
- Manage invitations from the CLI or a dashboard on a dedicated host or under `/admin`. Restrict dashboard access to a Pocket ID group.
- Keep Jellyfin observation private with an optional home relay. The guest and admin interfaces follow the system theme with light and dark overrides.

**Install** the Linux amd64 or arm64 image from `ghcr.io/evan-ribbey/admitarr:v0.1.0`. The standalone relay downloads are optional.

**Upgrading from RC8?** Back up the stopped stack, keep your project name, data, secrets, URLs and proxy routes, and update all services to the stable index digest. Existing invitations carry over.
