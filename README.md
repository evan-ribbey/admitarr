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
  <a href="docs/FAQ.md">FAQ</a>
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

Copy the link before closing the dialog and send it privately. You can check progress or revoke the invitation from the dashboard. The [CLI](docs/OPERATIONS.md) supports the same tasks.

## Run Admitarr

The [default Compose file](examples/compose.yaml) pulls `ghcr.io/evan-ribbey/admitarr:latest` from GitHub Container Registry. It runs the wizard on loopback port **8484** and the dashboard on **8487**.

### First install

Download [compose.yaml](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.yaml) and [.env.example](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/.env.example). These commands create a new directory and save the example as `.env`. No Git checkout is needed.

```sh
mkdir -m 700 admitarr &&
cd admitarr &&
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.yaml -o compose.yaml &&
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/.env.example -o .env
```

[Finish setup](docs/QUICKSTART.md#1-prepare-the-host) from the storage step. Prepare the data directory, choose dashboard sign-in, edit `.env` and configure your proxy before starting Compose.

### Optional features

With the default host file, uncomment the settings you need in `.env`. Both features start disabled. Store credentials in the files shown below.

| Feature | Enable in `.env` | Also set |
| --- | --- | --- |
| [Tailscale observation](docs/NETWORKING.md#configure-the-vps) | `ADMITARR_TAILSCALE_FILE=./secrets/observer` | Private API URL, peer IP and Jellyfin provider ID |
| [Create Pocket ID users in the dashboard](docs/ADMIN.md#enable-provisioning) | `ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator` | Guest group UUID |

Run `docker compose up -d --wait` after changes. [Migrating from overlays?](examples/README.md#switch-from-host-overlays)

### Upgrade

Review the [release notes](https://github.com/evan-ribbey/admitarr/releases/latest), [back up your data](docs/RELEASE.md#upgrade-and-rollback), then run this from your stack directory.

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
