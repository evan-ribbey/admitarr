# Changelog

## Unreleased

Admitarr 0.2 guides guests through their first sign-in and lets hosts match the invitation to their Pocket ID site.

### Guest setup

- Explain passkeys and switching apps. Guests can confirm when they see their Jellyfin library and retry a blocked setup tab while the one-time link is still available.
- Keep the TV code and keyboard focus during checks. Respect **Skip TV setup** and offer a retry if Jellyfin is blocked or the Seerr helper closes or times out.
- Wrap steps and dashboard filters at larger text sizes. Announce dashboard updates and preserve keyboard focus after actions.

### Branding and administration

- Customize names, welcome text, instructions and artwork in **Guest experience** or through environment settings. Shared link previews omit guest details and leave invitations unused.
- Set `ADMITARR_BRAND_FROM_POCKET_ID=true` to sync the public instance name, logo and background at startup and hourly. Explicit overrides win. Artwork supports up to 10 MiB per image, including animated images and sandboxed SVGs.
- Upload only changed artwork. Keep the last working logo during temporary fetch failures and preserve JPEG orientation.
- End all dashboard sessions and pending sign-ins, protect newer sessions from stale tabs and record administrative events without guest details or tokens. Validate usernames before creating accounts.
- Report environment settings read at startup, unused or blank variables and saved branding overrides. Identify invalid settings and unreadable secret files by variable name.
- Show the current invitation stage in a compact dashboard. Keep Pocket ID sign-out in the footer and remove the header Lock button.

### Upgrading from 0.1.0

- [Back up the stack and update Compose](https://github.com/evan-ribbey/admitarr/blob/main/docs/RELEASE.md#upgrading-to-02) before starting. Create `data/branding` for UID 65532, mount it read-only in the wizard and review memory limits for both services.
- New-account links default to four hours. Existing invitations keep their deadlines. The current example clears expired records daily. Set `ADMITARR_PRUNE_INTERVAL=0` for manual cleanup.
- Reserve space for redemption and manual progress within the 4 MiB snapshot limit. Optional checks can fall back to instructions when space runs low.

## v0.2.0-rc.6

From RC5, update the shared Compose image and any separate Admitarr pins to `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.6`. Keep your existing settings, secrets, mounts and invitation data. See the [upgrade and rollback guide](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.6/docs/RELEASE.md#upgrading-to-02).

- Omit configured storage paths from startup preflight errors and report a listening address only after the port opens.
- Discard delayed dashboard responses after local session expiry and return keyboard focus to sign-in.
- Clarify how guests can continue manually when an integration is unavailable.
- Test direct upgrades from v0.1.0 and maximum-size artwork under the example Compose memory limits in CI.

## v0.2.0-rc.5

From RC4, change the shared image and any separate Admitarr pins to `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.5`. Keep your Compose settings, secrets, mounts and invitation data. [Upgrade and rollback guide](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.5/docs/RELEASE.md#upgrading-to-02).

- Check [startup diagnostics](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.5/docs/OPERATIONS.md#check-startup-configuration) for variables read, empty or unused by each service, saved branding overrides and configuration errors. No logging flag is required.
- See more invitations on mobile and the current setup stage for each guest. The header Lock button is gone. Local key access still expires after inactivity or reload. Pocket ID users can sign out in the footer.
- Find manual navigation beside setup actions and choose **Skip TV setup** or **My TV is connected**. The updated guide includes a ticket on the final screen and honors reduced motion.

## v0.2.0-rc.4

From RC3, change the shared Compose image to `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.4` and update any separate image pins. Keep your existing `.env`, mounts, memory limits and invitation data. See the [upgrade and rollback guide](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.4/docs/RELEASE.md#upgrading-to-02).

- Wrap guest steps and dashboard filters on narrow screens with enlarged text.
- Make Pocket ID setup easier to retry with a keyboard. Keep focus near the last dashboard action and announce updates to screen readers.
- Refresh the screenshots and upgrade guide. Extend the browser pilot to rehearse an upgrade with an invitation created on 0.1.0.

## v0.2.0-rc.3

Pin `ghcr.io/evan-ribbey/admitarr:v0.2.0-rc.3` to try this candidate. The stable image remains on v0.1.0. From RC2, keep your existing `.env` and invitation data. See the [RC3 upgrade and rollback guide](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.3/docs/RELEASE.md#testing-rc3).

### Guest setup

- Retry a blocked Pocket ID setup tab without redeeming the invitation again. The one-time link stays in memory only while the setup step is active.
- Keep the Quick Connect code and keyboard focus through status updates. Honor **Skip for now** during a check and let guests retry a blocked Jellyfin tab.
- Return to the wizard with a retry option if the Seerr helper closes, cancels or times out.

### Dashboard and branding

- Import Pocket ID artwork up to 10 MiB per file without a separate pixel cap. The dashboard and local files accept the same formats. SVGs are sandboxed, and animated images keep their frames.
- Preserve JPEG orientation and keep the last working logo when the preferred Pocket ID artwork temporarily fails.
- Open guest settings and edit text without transferring existing images. Upload only changed images, with more time for slow connections.
- Prevent a stale dashboard tab from signing out a newer session. Validate usernames before provisioning and compare Pocket ID UUIDs consistently.

### Operations

- Reserve space for redemption and manual progress within the 4 MiB snapshot limit. When space runs low, optional checks can fall back to manual instructions.
- Pass branding overrides to both services in host and bridge examples. Review the [Compose memory limits](https://github.com/evan-ribbey/admitarr/blob/v0.2.0-rc.3/docs/BRANDING.md#image-formats-and-size) before upgrading. Back up dashboard artwork before using formats or sizes unsupported by RC2.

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
