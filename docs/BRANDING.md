[Admitarr](../README.md) / [Docs](README.md) / Guest experience

# Make invitations feel familiar

**Requires 0.2.** Check the [upgrade guide](RELEASE.md#upgrading-to-02) for the required mounts and memory settings. The v0.1.0 image ignores them.

## Reuse Pocket ID branding

Automatic sync is off by default. To enable it, add this line to `.env`.

```dotenv
ADMITARR_BRAND_FROM_POCKET_ID=true
```

If you already have a Compose file, add the following entry under `x-brand` so both services receive the setting, then recreate both containers with `docker compose up -d`.

```yaml
  ADMITARR_BRAND_FROM_POCKET_ID: "${ADMITARR_BRAND_FROM_POCKET_ID:-false}"
```

Admitarr uses the Pocket ID app name for the wizard heading and sign-in instructions. The wizard tries the square logo first, then the dark and light versions of the wide logo. The background also serves as the link preview unless you supply a separate preview image.

For each field, **dashboard overrides win**, followed by explicit environment values, Pocket ID and built-in defaults. Clear any dashboard and environment values you want to inherit. To keep your own heading, set `ADMITARR_BRAND_NAME="Family Cinema"`. If Jellyfin uses a different button label, set `ADMITARR_BRAND_PROVIDER` to match it.

Admitarr reads public configuration and artwork from `ADMITARR_POCKET` over HTTPS at startup and hourly. It sends no API key or cookies and serves the images locally. The [same artwork rules](#image-formats-and-size) apply to sync, dashboard uploads and local files. On a failed refresh, Admitarr logs the affected fields, keeps their last good values in memory and retries in five minutes. After a restart it uses local defaults until the first successful refresh. Removing artwork in Pocket ID resets that default on the next refresh.

## Use the dashboard

1. Open **Guest experience** in the [dashboard](ADMIN.md).
2. Enter the name guests see on the sign-in button in Jellyfin. If you call your Pocket ID instance **Family Login**, use that name here too. This changes the wizard instructions. Configure the actual sign-in button separately in Jellyfin.
3. Set a welcome title and message. Add optional short notes for any step. The built-in instructions and safety reminders stay visible.
4. Expand **Logo, background and link preview** to upload copies of your artwork. Check the sample title and message, then choose **Save guest settings**.

The editor transfers only the files you change. To remove just the logo override, choose **Use default logo** and save. The background and link preview have separate controls. If another admin saves first, reopen the editor to see the latest settings before trying again.

Changes apply to all invitations on the next page load. Existing links still work. Let anyone using a one-time sign-in link finish before refreshing. Everything you enter is public, including the step notes. Keep guest information, credentials and private links out.

Dashboard values override environment defaults **per field**. Clear a field or choose **Use default** for an image to inherit its default. **Clear overrides → Save guest settings** resets everything. The dashboard writes `/data/branding/branding.json`. The Compose examples mount that directory read-only in the guest container. Back up the entire data directory.

### Upgrading an existing stack

Stop both services and back up `data/`. From your stack directory, run `sudo install -d -o 65532 -g 65532 -m 0700 data/branding` before starting the updated Compose file. If you tested the earlier development build, move `data/branding.json` to `data/branding/branding.json` while stopped. Preserve ownership and do not overwrite existing settings. Stable 0.1.0 has no branding file to move.

For custom Compose files, keep the writable `./data:/data` mount for invitation state. Add `./data/branding:/data/branding:ro` to the wizard only. Keep one admin instance with write access. Leave the filename `branding.json` reserved for settings. A malformed file prevents startup. A running wizard keeps the last valid settings if a reload fails.

## Use environment variables

The [default Compose example](../examples/compose.yaml) passes the same settings to both services. Update an older Compose file to include the new environment entries, preserving local changes. For a custom stack, pass these variables to both the wizard and the admin service and mount the same data directory. Recreate both containers after changing defaults or replacing files.

| Variable | What guests see | Limit |
| --- | --- | --- |
| `ADMITARR_BRAND_NAME` | Site name in the header and preview | 40 characters |
| `ADMITARR_BRAND_PROVIDER` | Name used for Pocket ID throughout setup | 40 characters |
| `ADMITARR_BRAND_TITLE` | Invitation heading and preview title | 80 characters |
| `ADMITARR_BRAND_WELCOME` | Welcome message and preview description | 240 characters |
| `ADMITARR_BRAND_SIGN_IN`, `ADMITARR_BRAND_LIBRARY`, `ADMITARR_BRAND_TV`, `ADMITARR_BRAND_REQUESTS` | Extra note for each step | 240 characters each |
| `ADMITARR_BRAND_LOGO` | Square logo and browser icon | Filename |
| `ADMITARR_BRAND_BACKGROUND` | Banner artwork | Filename |
| `ADMITARR_BRAND_PREVIEW` | Social card, ideally 1200 × 630 | Filename |

Use single-line plain text. For example, save a copy of your Pocket ID logo at `./data/branding/logo.png`, readable by UID 65532, and add these lines to `.env`.

```dotenv
ADMITARR_BRAND_NAME="Family Cinema"
ADMITARR_BRAND_PROVIDER="Family Login"
ADMITARR_BRAND_LOGO=logo.png
ADMITARR_BRAND_LIBRARY="Choose Movies or Shows to start watching."
```

## Image formats and size

**From 0.2.0-rc.3 onward**, each image can be up to **10 MiB** with no separate pixel limit. RC2 itself accepts only PNG and JPEG up to 512 KiB, 2400 pixels per side and 2.4 megapixels total.

Admitarr accepts Pocket ID’s PNG, JPEG, SVG, WebP, GIF and AVIF artwork, plus ICO and older HEIC assets. Browsers and messaging apps decide what they can display. HEIC support varies. For the widest link preview support, choose a dedicated PNG or JPEG without changing your Pocket ID background.

Admitarr checks file contents and serves compressed images locally. SVGs are sandboxed. Scripts and external resources are blocked, so use self-contained SVGs. Treat all artwork as public, including embedded metadata. Admitarr preserves JPEG orientation and removes common PNG and JPEG metadata. Other formats may keep it.

The updated Compose examples allow 256 MiB for the wizard and 512 MiB for the dashboard. These are ceilings, not reservations. For an existing stack, copy the `mem_limit` and `GOMEMLIMIT` values for both services from the [example](../examples/compose.yaml) when using large images. A dashboard save with three maximum-size images takes about 40 MiB of JSON. If you set a proxy body limit, allow 41 MiB on the dashboard’s branding save route. The dashboard allows two minutes to receive a save. On slow connections, save one image at a time. Automatic sync does not send artwork through that route.

## Check a Messages preview

Paste the **public home URL** into a private conversation to check the card without sharing a real invitation. The guest page serves Open Graph tags before JavaScript runs. The preview uses the dedicated image, then the background, then the [built-in landscape](../internal/web/assets/preview.jpg). Apps choose what to display and may cache an older card.

Allow public HTTPS requests to `/` and `/assets/preview` through your tunnel or proxy without an interactive challenge. Check that `ADMITARR_URL` is the public wizard origin. Keep admin access protected. All invitations share one card. Fetching it never accepts an invitation. The full link, including everything after `#`, is still private. Never submit it to an online preview debugger.
