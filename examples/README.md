# Choose a Compose example

Follow the [two-file quick start](../docs/QUICKSTART.md) for a prebuilt installation. Save **one base** as `compose.yaml` beside `.env`, `data/` and `secrets/`. Run Compose from that directory. Only source builds require a checkout.

| Proxy location | Base to copy | Wizard target |
| --- | --- | --- |
| Linux host or host-networked tunnel | [compose.yaml](compose.yaml) | `http://127.0.0.1:8484` |
| Shared Docker network, source build | [bridge/compose.yaml](bridge/compose.yaml) | `http://admitarr:8484` |
| Shared Docker network, prebuilt image | [bridge/compose.release.yaml](bridge/compose.release.yaml) | `http://admitarr:8484` |

## Host or bridge

- **Host** is the default. It includes the [dashboard](../docs/ADMIN.md#start-the-dashboard) on loopback port 8487. Prepare a local key or [Pocket ID sign-in](../docs/ADMIN.md#pocket-id-sign-in) first. Keep `ADMITARR_LOOPBACK_ONLY` enabled. The default pulls `ghcr.io/evan-ribbey/admitarr:latest`. For local development in a repository checkout, replace the `image` line under `x-runtime` with `build: .` and run `docker compose up -d --build --wait`.
- **Bridge** connects to the existing external network named by `PROXY_NETWORK`. The wizard listens on the container network. Manage invitations with the [CLI](../docs/OPERATIONS.md) or add the dashboard separately. A bridge-networked proxy cannot reach the host’s loopback dashboard at its own `127.0.0.1`.

Both the host base and the dashboard overlay support a [dedicated host or shared `/admin` path](../docs/ADMIN.md#dashboard-url). Both the host and bridge release bases include optional operator and Seerr profiles.

## Switch from host overlays

If you use the default host network, both options are built in. For a new stack, set the paths in [the example environment file](../.env.example) and leave `COMPOSE_FILE` unset. For an existing stack, keep your local settings and credentials.

1. Back up the local files. Compare your `compose.yaml` with the [current host file](compose.yaml). Merge the optional binds and environment entries for the wizard and admin service. Preserve other customizations and remove duplicate mounts targeting the same paths.
2. For [Tailscale](../docs/NETWORKING.md#configure-the-vps), set `ADMITARR_TAILSCALE_FILE=./secrets/observer`. Keep the private API URL, peer IP and provider ID. For [dashboard provisioning](../docs/ADMIN.md#enable-provisioning), set `ADMITARR_ADMIN_PROVISION_FILE=./secrets/operator` and keep the guest group UUID.
3. Remove the corresponding overlay entries from `COMPOSE_FILE`, command-line flags and Komodo. Unset `COMPOSE_FILE` if only the base remains. A legacy overlay can keep a feature enabled even when the new file setting is empty.
4. Run `docker compose config --quiet` and `docker compose up -d --wait`. For Tailscale, confirm `docker compose exec -T admitarr /admitarr doctor` reports a pinned Tailscale IP. For provisioning, check for **Create a new account** in the dashboard.

## Optional overlays

For a standalone installation, download only the overlays you need. Keep their relative paths so the examples in this guide work. For example, to add the optional dashboard to a bridge deployment, run this in the stack directory.

```sh
mkdir -p examples
curl -fsSL https://raw.githubusercontent.com/evan-ribbey/admitarr/main/examples/compose.admin.yaml -o examples/compose.admin.yaml
```

Set `COMPOSE_FILE` in `.env` only if combining files. Start with your local `compose.yaml`, then append paths separated by `:` on Linux. Include `compose.override.yaml` explicitly if you use one. Keep the same order for every command.

| File | Compatible base | Purpose |
| --- | --- | --- |
| [compose.admin.yaml](compose.admin.yaml) | GHCR bases without a dashboard | Add a Linux host-loopback dashboard on the same image |
| [compose.admin-provision.yaml](compose.admin-provision.yaml) | Bridge or older host with admitarr-admin | Allow new Pocket ID accounts from the console |
| [compose.tailscale.yaml](compose.tailscale.yaml) | Bridge or older host | Pin outbound Jellyfin observation to a private peer |
| [bridge/compose.host.yaml](bridge/compose.host.yaml) | Bridge only | Publish the wizard on host loopback while retaining bridge isolation |
| [bridge/compose.provision.yaml](bridge/compose.provision.yaml) | Bridge source only | Add the one-shot Pocket ID operator |
| [bridge/compose.seerr.yaml](bridge/compose.seerr.yaml) | Bridge source only | Add the Seerr helper and enable it in the wizard |

## Migrate an existing checkout

> [!WARNING]
> Older revisions tracked the root Compose files. Updating removes unmodified tracked copies and can conflict with local edits. Back up your deployment files privately outside the checkout **before pulling**. Keep your data, secrets, project name and previous image reference.

1. Record which files your running stack uses, including any Komodo settings. If you modified tracked files, preserve those edits before updating. A fresh checkout is an option for reviewing changes without touching the live directory.
2. To keep the previous network layout, restore your saved base as `compose.yaml` or copy the matching bridge base above. Keep local overrides. Update overlay paths in `.env` and Komodo. For example, a previous release stack with a loopback port and private observer becomes `COMPOSE_FILE=compose.yaml:examples/bridge/compose.host.yaml:examples/compose.tailscale.yaml`.
3. To switch to host networking, start from the default instead. Remove the bridge overlays, retain your observer settings and check that your proxy can reach host loopback. Do not combine host networking with port mappings.
4. Run `docker compose config --quiet` and verify the selected image, volumes and tunnel target before recreating services. Keep one writer stack per data directory. Run [doctor](../docs/OPERATIONS.md) afterward.

For a checkout pinned to an older release tag, use the Compose layout documented at that tag.
