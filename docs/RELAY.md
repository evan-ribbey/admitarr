[Admitarr](../README.md) / [Docs](README.md) / Deployment

# Home relay

Keep the native Jellyfin key on a trusted home server. The VPS gets a different token with access to [three read-only endpoints](JELLYFIN.md#verify-access).

| Component | Runs on | Holds |
| --- | --- | --- |
| Admitarr wizard | VPS | Relay token |
| Tailscale Serve | Home node | HTTPS endpoint |
| Optional relay | Same home node, `127.0.0.1:8486` | Relay token and native Jellyfin key |

> [!IMPORTANT]
> Keep the relay private. Its responses contain usernames, device and session identifiers and sign-in events. Never publish it through Funnel or a public tunnel.

## Use a prebuilt relay

[Verify the downloads](RELEASE.md#verify-release-assets) and use the binary for the home node. On Windows x64, compare `(Get-FileHash .\admitarr-relay-windows-amd64.exe -Algorithm SHA256).Hash` with its entry in `SHA256SUMS`. Copy the verified file to `C:\ProgramData\Admitarr\admitarr-relay.exe`. On Linux install the matching binary as `/usr/local/bin/admitarr-relay` with mode 0755. Run the executable with `version` to confirm its revision.

Skip the checkout, Go installation and build commands below when using a release binary. Still prepare the credentials, private listener and Tailscale route.

## 1. Prepare the home host

Join the host to the tailnet. If building from source, check out the matching revision and install Go 1.25.5 or newer. The relay builds separately from the wizard image.

### Windows

Run in PowerShell from the checkout for source builds. Prepare `C:\ProgramData\Admitarr` with access restricted to the service account and administrators. Save the native API key alone in `jellyfin.key`.

**Build once and generate a token**

```powershell
$dir = 'C:\ProgramData\Admitarr'
# Prepare and restrict the directory first. Do not overwrite an existing token.
# Skip this command if you installed a verified relay binary.
go build -trimpath -o "$dir\admitarr-relay.exe" ./cmd/admitarr-relay
$tokenPath = Join-Path $dir 'relay.token'
if (Test-Path -LiteralPath $tokenPath) { throw 'Existing relay token found' }
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
[IO.File]::WriteAllText($tokenPath, [Convert]::ToBase64String($bytes), [Text.Encoding]::ASCII)
```

**Start the relay**

```powershell
$dir = 'C:\ProgramData\Admitarr'
$env:ADMITARR_RELAY_UPSTREAM = 'http://127.0.0.1:8096'
$env:ADMITARR_JELLYFIN_KEY_FILE = Join-Path $dir 'jellyfin.key'
$env:ADMITARR_RELAY_TOKEN_FILE = Join-Path $dir 'relay.token'
& "$dir\admitarr-relay.exe"
```

For unattended use, run only the startup block under a dedicated account at boot with automatic restart.

<details>
<summary><strong>Linux instructions</strong></summary>

Use a private directory for both credentials. The following example assumes you have placed the native key in `/etc/admitarr/jellyfin.key` and a separate random 32-byte secret encoded as Base64 in `/etc/admitarr/relay.token`.

```bash
# Source build only. Skip both commands if the binary is already installed.
go build -trimpath -o ./admitarr-relay ./cmd/admitarr-relay
sudo install -m 0755 ./admitarr-relay /usr/local/bin/admitarr-relay
export ADMITARR_RELAY_UPSTREAM=http://127.0.0.1:8096
export ADMITARR_JELLYFIN_KEY_FILE=/etc/admitarr/jellyfin.key
export ADMITARR_RELAY_TOKEN_FILE=/etc/admitarr/relay.token
/usr/local/bin/admitarr-relay
```

</details>

The upstream must be an origin without a path. HTTP is accepted only on numeric loopback addresses. Use trusted HTTPS for a separate Jellyfin host or a server that redirects local HTTP. The relay refuses redirects.

## 2. Enable Tailscale Serve

In a second terminal, check existing [Serve mappings](https://tailscale.com/docs/reference/tailscale-cli/serve) before selecting an unused port. Enable tailnet HTTPS if prompted.

```sh
tailscale serve status
tailscale ip -4
tailscale serve --bg --https=8443 http://127.0.0.1:8486
tailscale serve status
```

Record the exact Serve HTTPS origin and home node address. Securely transfer **only the relay token** to `./secrets/observer` on the VPS.

## 3. Restrict access

Allow only the VPS to reach the relay port. With the example tags already assigned, add this entry to the existing [grants array](https://tailscale.com/docs/reference/syntax/grants).

```json
{"src":["tag:admitarr-vps"],"dst":["tag:jellyfin-observer"],"ip":["tcp:8443"]}
```

Review broader rules too. A narrow grant cannot undo a wider allowance. Verify an unrelated node cannot connect.

**Next** → [Configure the VPS](NETWORKING.md#configure-the-vps)
