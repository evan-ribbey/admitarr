[Admitarr](../README.md) / [Docs](README.md) / Deployment

# Cloudflare Tunnel and Tailscale

Run the wizard on a VPS while keeping Jellyfin observation private. Choose how guests reach the wizard independently of how the wizard reaches the API.

Keep the [admin console](ADMIN.md) separate on loopback port 8487. Use SSH, a dedicated private hostname or an explicit [dashboard route](#route-the-dashboard).

```mermaid
flowchart TD
    B["Guest browser"] --> C["Cloudflare Tunnel"]
    C --> W["Admitarr on VPS"]
    B --> J["Jellyfin guest URL"]
    W -->|HTTPS to pinned IP| T["Tailscale Serve at home"]
    T --> R["Loopback relay"]
    R -->|Three reads| H["Jellyfin server"]
    J --> H
```

## Choose the ingress

| Where the proxy runs | Wizard target | Setup |
| --- | --- | --- |
| Host-installed or host-networked cloudflared | `http://127.0.0.1:8484` | Default [host example](../examples/compose.yaml). Keep loopback-only enabled. |
| Docker network shared with NPM, Caddy, Traefik or cloudflared | `http://admitarr:8484` | Copy a [bridge base](../examples/README.md) and set `PROXY_NETWORK`. |
| Native Linux wizard and proxy | `http://127.0.0.1:8484` | Set `ADMITARR_LOOPBACK_ONLY=true` on the wizard. |

The default wizard shares the Linux host network. Do not add port mappings. A bridge-networked proxy has its own localhost and needs a shared network with the wizard. Leave `ADMITARR_LOOPBACK_ONLY` unset on the bridge.

**Seerr on another host?** Its [three helper routes](SEERR.md#route-the-helper) belong on the Seerr origin. Run the same image there with the `seerr-bridge` command and the three browser origins (`ADMITARR_URL`, `ADMITARR_JELLYFIN`, `ADMITARR_SEERR`). For a host-networked helper set `ADMITARR_LOOPBACK_ONLY=true`. Enable `ADMITARR_SEERR_BRIDGE=true` on the wizard without starting a second helper on the VPS.

## Choose the Jellyfin route

| Mode | Destination |
| --- | --- |
| [Guided](QUICKSTART.md) | No key, no observer calls. |
| [Direct](JELLYFIN.md#configure-a-direct-https-endpoint) | `ADMITARR_JELLYFIN_API` over HTTPS. Without this setting the key goes to the guest origin. |
| **Pinned Tailscale** | One fixed peer IP, with TLS verified against the API hostname. No public DNS fallback. |

For a VPS, [set up the home relay](RELAY.md) first or use a restricted private HTTPS gateway you already operate. A direct tailnet connection to Jellyfin also works but places the native key on the VPS.

## Configure the VPS

Follow [host preparation](QUICKSTART.md#1-prepare-the-host), then set the following values in `.env`. Use the home node’s actual Tailscale IP and the hostname on its TLS certificate.

```dotenv
ADMITARR_URL=https://welcome.example.com
ADMITARR_POCKET=https://auth.example.com
ADMITARR_JELLYFIN=https://media.example.com
ADMITARR_SEERR=https://requests.example.com
ADMITARR_JELLYFIN_API=https://observer.example-tailnet.ts.net:8443
ADMITARR_JELLYFIN_TAILSCALE_IP=100.100.12.34
ADMITARR_JELLYFIN_PROVIDER=pocket-id
```

| Setting | Use |
| --- | --- |
| `ADMITARR_JELLYFIN` | Guest-facing address for phones and TVs |
| `ADMITARR_JELLYFIN_API` | Full HTTPS origin from Serve, including its port |
| `ADMITARR_JELLYFIN_TAILSCALE_IP` | Home node IP, never the VPS IP |
| `ADMITARR_JELLYFIN_PROVIDER` | Exact case-sensitive [provider ID](JELLYFIN.md#prepare-jellyfin-security) |

### Select the Compose files

With the default host file, add this line to `.env` to enable the pinned route. Keep the credential itself in the file. With this path set, the wizard checks all three observer settings at startup.

```dotenv
ADMITARR_TAILSCALE_FILE=./secrets/observer
```

The host must already have a route to the peer over Tailscale. This setting does not install Tailscale or change public ingress.

<details>
<summary>Bridge or older host file</summary>

Use the overlay instead of the new file setting.

For a two-file installation, run this in your stack directory to download the overlay.

```sh
mkdir -p examples
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.tailscale.yaml -o examples/compose.tailscale.yaml
```

For a single base file, add this to `.env`. If you already use overlays, append `:examples/compose.tailscale.yaml` to your existing `COMPOSE_FILE` value.

```dotenv
COMPOSE_FILE=compose.yaml:examples/compose.tailscale.yaml
```

For one self-contained file, merge the [observer settings](../examples/compose.tailscale.yaml) into the existing wizard service instead and leave `COMPOSE_FILE` unset. Preserve `./data:/data` and the other environment entries. Remove any old key mount targeting `/run/secrets/jellyfin`. Keep the same project and data directory in Komodo.

</details>

### Start and check

Put the relay token in `./secrets/observer`. In relay mode the native Jellyfin key stays at home.

```bash
sudo chown 65532:65532 ./secrets/observer
sudo chmod 0400 ./secrets/observer
docker compose config --quiet
docker compose up -d --wait
docker compose exec -T admitarr /admitarr doctor
```

Expect **pinned Tailscale IP (no DNS fallback)** and three readable APIs. Run this inside the wizard container. The regular health check only tests its listener.

<details>
<summary>Source build or native wizard</summary>

- For a source build, add `--build` to the startup command.
- A native wizard needs `ADMITARR_JELLYFIN_ROUTE=tailscale` and `ADMITARR_JELLYFIN_KEY_FILE` pointing to the observer credential. Export the other settings above as well. The host template or bridge overlay supplies these settings for containers.

</details>

## Add the Cloudflare route

1. In [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/get-started/), publish the exact welcome hostname as HTTP to the [wizard target](#choose-the-ingress).
2. Keep `ADMITARR_URL` as the public HTTPS origin. Preserve `Origin` and browser cookies.
3. Bypass edge caching, page rewriting and script injection. Exclude credentials, URLs and request bodies from logs. Cloudflare terminates public TLS.
4. If using Access, ensure new guests can reach setup before they have a Pocket ID account.

<details>
<summary>Locally managed tunnel example</summary>

Place the [hostname rule](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/local-management/configuration-file/) before the final catch-all. Keep your other applications intact.

```yaml
ingress:
  - hostname: welcome.example.com
    service: http://127.0.0.1:8484
  - service: http_status:404
```

</details>

> [!IMPORTANT]
> This setup changes only Admitarr’s observer traffic. Review existing Jellyfin proxy rules separately. Normal clients need API access. Test before restricting `/Users` or `/Sessions`. For a fully private Jellyfin service, guests also need a VPN or private network route.

## Route the dashboard

For a dedicated private host, forward that host to `http://127.0.0.1:8487` on the VPS. Keep the guest tunnel unchanged.

For a [shared hostname](ADMIN.md#shared-hostname), put the admin rule **before** the pathless guest rule. In a dashboard-managed tunnel, use the same hostname twice and enter `^/admin(/.*)?$` in the first rule’s Path field. For host-networked cloudflared, the equivalent local configuration is below.

```yaml
ingress:
  - hostname: welcome.example.com
    path: '^/admin(/.*)?$'
    service: http://127.0.0.1:8487
  - hostname: welcome.example.com
    service: http://127.0.0.1:8484
  - service: http_status:404
```

Preserve the prefix, external Host, Origin, cookies and callback query. Disable caching and query logging. Restrict and rate-limit the admin route without blocking guest onboarding. Keep both ports bound to loopback. No Jellyfin or Tailscale changes are needed.

Check that `/admin`, `/admin/` and `/admin/oidc/callback` reach the console. Requests for `/`, `/assets/`, `/api/` and `/administrator` should still go to the wizard. If `/admin` returns 404 or reaches the wizard, check the order of the [tunnel rules](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/local-management/configuration-file/).

## Verify the private route

- [ ] On Linux with kernel Tailscale, run `ip route get 100.100.12.34` using the real peer IP. Check Docker forwarding, the interface and firewall rules.
- [ ] Verify the observer in the container. A userspace-only SOCKS proxy cannot handle the pinned TCP connection.
- [ ] Stop the **test** relay briefly. Doctor should fail, guided steps should remain available and the public host should receive no observer calls.
- [ ] Restore the relay and start a fresh attempt. Changing the API origin invalidates pending observation baselines.

The dialer accepts addresses in `100.64.0.0/10` or `fd7a:115c:a1e0::/48`. It bypasses DNS and proxy variables and refuses redirects. IP pinning cannot prove which interface carries traffic. Enforce egress rules on the host. For an RFC1918 destination behind a subnet router, use a direct private HTTPS origin and OS routing.

**Returning to guided mode** — Clear `ADMITARR_TAILSCALE_FILE` in the default host setup. For a legacy layout, remove the observer overlay or merged observer settings and all Jellyfin key settings together. Removing the route alone could restore direct mode. Recreate the wizard. If retiring the relay, remove only its dedicated Serve mapping and revoke both credentials.

[Troubleshoot the observer](FAQ.md#the-private-observer-is-offline)
