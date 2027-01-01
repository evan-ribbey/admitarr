<p align="center">
  <img src="docs/assets/admitarr.svg" width="100%" alt="Admitarr">
</p>

<p align="center">
  <strong>One invite for Pocket ID, Jellyfin &amp; Seerr.</strong><br>
  Help guests sign in, connect a TV and request their first movie.
</p>

<p align="center">
  <a href="docs/QUICKSTART.md"><strong>Quick start</strong></a> &nbsp;·&nbsp;
  <a href="docs/README.md">Documentation</a> &nbsp;·&nbsp;
  <a href="docs/FAQ.md">FAQ</a> &nbsp;·&nbsp;
  <a href="ROADMAP.md">Roadmap</a>
</p>

![Three mobile screens showing passkey enrollment, Jellyfin TV pairing and the completed setup](docs/assets/guest-setup.jpg)

## How it works

Send one private link. Your guest can follow the instructions on a phone, leave to sign in and return to the same tab. **Next** and **Back** work even if an automatic check is unavailable.

| Step | Guest action | Optional check |
| --- | --- | --- |
| [Pocket ID](docs/PROVISION.md) | Save a passkey or use an existing one. | A passkey exists on the expected account. |
| [Jellyfin](docs/JELLYFIN.md) | Sign in with Pocket ID and open the library. | Jellyfin Security and a fresh web session match. |
| [TV](docs/TV.md) | Enter the TV code and approve it in Jellyfin. | A recognized TV reports activity after approval. |
| [Seerr](docs/SEERR.md) | Sign in to request movies and shows. | A browser helper reports a matching Jellyfin account. |

Guests can skip TV and Seerr. Each service still controls its own sign-in and permissions.

## Send an invitation

In the [admin dashboard](docs/ADMIN.md), choose **New invitation**. Pick the option that matches the guest.

| Pocket ID account | What happens |
| --- | --- |
| **Existing account** | Create a 72-hour guide link. Check any required Jellyfin group membership in Pocket ID first. |
| **Create a new account** | [Enable provisioning](docs/ADMIN.md#enable-provisioning) to create a non-admin user, assign a group and include a one-time Pocket ID sign-in link. |

New-account links default to four hours in 0.2 and 24 hours in 0.1.0. Copy the link before closing the dialog and send it privately. You can check progress or revoke the invitation from the dashboard. The [CLI](docs/OPERATIONS.md) supports the same tasks.

![Dashboard with unused, started, finished and expired invitations](docs/assets/dashboard.jpg)

### Guest experience in 0.2

[Customize the guide](docs/BRANDING.md) with a welcome message, sign-in name, step tips and artwork. Set `ADMITARR_BRAND_FROM_POCKET_ID=true` to [reuse your Pocket ID name, logo and background](docs/BRANDING.md#reuse-pocket-id-branding). Each image can be up to 10 MiB. Invitation previews share the same public text and artwork for every guest.

These features require a [0.2 build](docs/RELEASE.md#upgrading-to-02). The default install follows the [latest stable release](https://github.com/evan-ribbey/admitarr/releases/latest).

## Run Admitarr

The [default Compose file](examples/compose.yaml) pulls `ghcr.io/evan-ribbey/admitarr:latest` from GitHub Container Registry. It runs the wizard on loopback port **8484** and the dashboard on **8487**.

### First install

**1. Download the two files** on your Linux Docker host. Save [compose.yaml](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.yaml) and [.env.example](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/.env.example). These commands create a new directory and save the example as `.env`. No Git checkout is needed.

```sh
mkdir -m 700 admitarr &&
cd admitarr &&
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.yaml -o compose.yaml &&
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/.env.example -o .env
```

**2. Prepare data and secrets** inside the new `admitarr` directory. The containers run as UID and GID 65532. Keep `data/` for invitations and progress across upgrades.

```sh
sudo install -d -o 65532 -g 65532 -m 0700 data data/branding
mkdir -m 0700 secrets
```

**3. Choose one dashboard sign-in method.**

**Local key** · Generate a key once. This command refuses to overwrite an existing key.

```sh
( umask 077; set -C; openssl rand -hex 32 > secrets/admin ) &&
  sudo chown 65532:65532 secrets/admin
```

Use `sudo cat secrets/admin` in a private terminal to retrieve the key. Save it in a password manager. For remote access, [open the dashboard over SSH](docs/ADMIN.md#open-the-dashboard).

<details>
<summary>Use Pocket ID instead of a local key</summary>

[Register the OIDC client](docs/ADMIN.md#pocket-id-sign-in) and configure the dashboard URL, client ID and allowed group name in `.env`. Save only the client secret in `secrets/admin-oidc`, then run the following commands.

```sh
chmod 0400 secrets/admin-oidc &&
  sudo chown 65532:65532 secrets/admin-oidc
```

</details>

**4. Configure and start Admitarr.** Replace the four example URLs at the top of `.env` with your HTTPS origins. [Route the guest hostname](docs/QUICKSTART.md#3-choose-one-proxy-layout) to `http://127.0.0.1:8484` on the host.

```sh
docker compose config --quiet &&
  docker compose up -d --pull always --wait
```

[Open the dashboard](docs/ADMIN.md#open-the-dashboard) and [send your first invitation](docs/QUICKSTART.md#5-send-a-first-invitation).

### Optional features

With the default host file, uncomment the settings you need in `.env`. Both features start disabled. Store credentials in the files shown below.

| Feature | Enable in `.env` | Also set |
| --- | --- | --- |
| [Tailscale observation](docs/NETWORKING.md#configure-the-vps) | `ADMITARR_TAILSCALE_FILE=./secrets/observer` | Private API URL, peer IP and Jellyfin provider ID |
| [Create Pocket ID users in the dashboard](docs/ADMIN.md#enable-provisioning) | `ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator` | Guest group UUID |

Run `docker compose up -d --wait` after changes. [Migrating from overlays?](examples/README.md#switch-from-host-overlays)

### Upgrade

**Moving from 0.1.0 or a release candidate?** Follow the [0.2 upgrade guide](docs/RELEASE.md#upgrading-to-02) first. Pulling an image leaves your local Compose settings unchanged.

For routine updates, review the [release notes](https://github.com/evan-ribbey/admitarr/releases/latest), [back up your data](docs/RELEASE.md#upgrade-and-rollback), then run this from your stack directory.

```sh
docker compose up -d --pull always --wait
```

Still using a source build or a digest variable? [Switch your local Compose file once](docs/RELEASE.md#earlier-installations). Future upgrades use the same command.

| Start here | What you’ll set up |
| --- | --- |
| [Docker Compose quick start](docs/QUICKSTART.md) | Send a first invitation without API keys. |
| [Cloudflare Tunnel and Tailscale](docs/NETWORKING.md) | Publish the wizard on a VPS while keeping the Jellyfin API key at home. |
| [Komodo and GHCR](docs/RELEASE.md) | Choose a version, verify downloads or roll back. |

Each non-root `scratch` image contains one static Go binary for Linux amd64 or arm64. Admitarr stores data locally and needs no database server, third-party Go modules, external fonts or analytics. [Architecture](docs/PLAN.md) · [Other Compose layouts](examples/README.md)

---

[Changelog](CHANGELOG.md) · [Guest walkthrough](docs/GUEST.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE)

Admitarr is an independent project. It is not affiliated with, endorsed by, or sponsored by Jellyfin, Pocket ID, or Seerr.
