[Admitarr](../README.md) / [Docs](README.md) / Deployment

# Docker Compose quick start

Start with an existing Pocket ID user. Compose pulls the prebuilt stable image from GHCR. Guest confirmation works without service API keys. See [upgrades and version selection](RELEASE.md) for existing installations.

**Before you start**

- A Linux host with Docker and Docker Compose v2. The commands use curl for downloads and OpenSSL for local key generation.
- Running Pocket ID, Jellyfin and Seerr services with HTTPS addresses.
- A dedicated HTTPS hostname for Admitarr and a reverse proxy or tunnel.
- A disposable non-admin account that can sign in to Jellyfin.
- A free loopback port for each [enabled service](PLAN.md#processes-and-ports). The host defaults use 8484 and 8487.

> [!IMPORTANT]
> **Already deployed?** Keep your existing files and follow the [0.2 migration steps](RELEASE.md#upgrading-to-02) or [routine upgrade guide](RELEASE.md#upgrade-and-rollback). The download commands are for new installations.

## 1. Prepare the host

**Download the two files.** Save [compose.yaml](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.yaml) and [.env.example](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/.env.example) together, naming the second file `.env`. Skip this block if you already ran it from the README.

```sh
mkdir -m 700 admitarr &&
cd admitarr &&
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.yaml -o compose.yaml &&
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/.env.example -o .env
```

For a proxy on a shared Docker network, download [the bridge release file](https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/bridge/compose.release.yaml) as `compose.yaml` instead of the host file.

**Prepare storage.** Run these commands inside your new `admitarr` directory.

```bash
sudo install -d -o 65532 -g 65532 -m 0700 data data/branding
mkdir -p -m 0700 secrets
```

The host example starts both the wizard and [dashboard](ADMIN.md). If you use the bridge example, skip this key generation and [review the dashboard options](../examples/README.md#optional-overlays).

For the host example, choose **one** admin sign-in method. For [Pocket ID](ADMIN.md#pocket-id-sign-in), configure the client, group and secret before starting. For a **local key**, run the following once.

```bash
# Generate the private dashboard key once. Never overwrite an existing key.
( umask 077; set -C; openssl rand -hex 32 > secrets/admin ) &&
  sudo chown 65532:65532 secrets/admin
```

Store the key in a password manager. The host dashboard requires the matching secret file at startup.

Use one wizard instance and a local Linux filesystem with file locking. Keep the data directory outside any web root.

## 2. Set the guest addresses

Edit `.env`. Use four distinct HTTPS origins with no paths, query strings or fragments.

```dotenv
ADMITARR_URL=https://welcome.example.com
ADMITARR_POCKET=https://auth.example.com
ADMITARR_JELLYFIN=https://media.example.com
ADMITARR_SEERR=https://requests.example.com
```

Use the Jellyfin URL guests can open on their devices. A private API address goes in a [separate setting](NETWORKING.md).

## 3. Choose one proxy layout

Keep `compose.yaml`, `.env`, `data/` and `secrets/` together in the stack directory. Leave `COMPOSE_FILE` unset for a single file.

| Proxy location | Local file | HTTP target |
| --- | --- | --- |
| Host-installed or host-networked `cloudflared` | Default host file. Keep `ADMITARR_LOOPBACK_ONLY: "true"` | `http://127.0.0.1:8484` |
| Container on an existing Docker network | Use the bridge release file from step 1 and set `PROXY_NETWORK` | `http://admitarr:8484` |

Point the welcome hostname at that target. For Nginx Proxy Manager, create a Proxy Host with the target scheme, hostname and port, then enable HTTPS. For a tunnel, see [Cloudflare routing](NETWORKING.md#add-the-cloudflare-route).

> [!IMPORTANT]
> Preserve the browser’s `Origin` header. Disable caching and request-body logging. Keep cookies, invitation links and authorization headers out of logs. Apply [per-client rate limits](../SECURITY.md#operator-controls) at the edge.

## 4. Start and verify

```bash
docker compose config --quiet
docker compose up -d --pull always --wait
docker compose exec -T admitarr /admitarr doctor
```

Expect a readable snapshot and guided mode for Pocket ID, Jellyfin and Seerr. In a fresh browser, opening the guest hostname directly should ask for an invitation. Check [dashboard access](ADMIN.md#open-the-dashboard) separately. The wizard health check does not test admin authentication.

## 5. Send a first invitation

Choose an **existing Pocket ID user** who can sign in or has a separate Pocket ID setup link. Check any required Jellyfin group membership first. For someone without an account, use [provisioning](PROVISION.md) instead.

Open the [dashboard](ADMIN.md#open-the-dashboard) through SSH or at your [configured HTTPS URL](ADMIN.md#dashboard-url) and select **New invitation → Existing account**. Enter the guest’s name, choose **Create invitation**, and copy the link before closing the dialog.

Alternatively, run the CLI in a private terminal. This also works with a wizard-only bridge deployment. “Alex” is a display label. The command creates a wizard link without looking up the user, changing groups or issuing a Pocket ID login code.

```bash
docker compose exec -T admitarr /admitarr invite "Alex"
```

Send the whole URL, including everything after `#`. The default deadline is 72 hours from creation. Ask the guest to open the link in their regular browser so they can [resume setup](FAQ.md#recover-an-accepted-invitation). Opening the page leaves the invitation available until they choose **Continue setup**.

Check progress privately with `docker compose exec admitarr /admitarr list`.

## Add automation when ready

The default host file includes [Tailscale observation](NETWORKING.md#configure-the-vps) and [dashboard provisioning](ADMIN.md#enable-provisioning). Set the corresponding file paths and required values in `.env`, then run `docker compose up -d --wait`. Leave `COMPOSE_FILE` unset for this layout.

- [Create accounts and check passkeys](PROVISION.md)
- [Detect Jellyfin sign-in](JELLYFIN.md) or [use a private observer on Tailscale](NETWORKING.md)
- [Pair TVs](TV.md) and [enable Seerr sign-in](SEERR.md)

> [!TIP]
> Keep the same Compose files for every command. When you set `COMPOSE_FILE` in `.env` on Linux, list all files separated by `:`, including `compose.override.yaml` if you use one. Explicit `-f` flags replace that selection.
