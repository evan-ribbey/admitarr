[Admitarr](../README.md) / [Docs](README.md) / Project

# Architecture

Admitarr runs the guest wizard and the admin dashboard as separate processes from one image. They share a local state file. The wizard has no admin routes or account creation credentials.

## Processes and ports

| Process | Default host listener | Responsibility |
| --- | --- | --- |
| `serve` | `127.0.0.1:8484` | Accept invitations, save progress and run optional checks. |
| `admin` | `127.0.0.1:8487` | Authenticate administrators and manage invitations. |
| CLI and one-shot operator | None | Inspect the deployment and manage invitations directly in local storage. |
| Optional `seerr-bridge` | `127.0.0.1:8485` | Serve [three static paths](SEERR.md#route-the-helper) on the Seerr origin. |
| Optional `admitarr-relay` | `127.0.0.1:8486` at home | Restrict the VPS to [three Jellyfin reads](JELLYFIN.md#verify-access). |

These addresses assume the [host Compose example](../examples/compose.yaml). The [bridge examples](../examples/README.md) put the wizard and Seerr helper on a Docker network. The admin process always binds to loopback. The relay is a separate executable for Windows or Linux.

## How requests travel

```mermaid
flowchart TD
    Guest["Guest browser"] --> Edge["HTTPS proxy"]
    Admin["Admin browser"] --> Edge
    Edge -->|Guest site| Wizard["Wizard"]
    Edge -->|Admin host or path| Console["Dashboard"]
    Console --> State["Local snapshot"]
    Wizard --> State
    CLI["Local CLI"] --> State
    Wizard -->|Optional passkey check| Pocket["Pocket ID"]
    Console -->|Optional OIDC or provisioning| Pocket
    Wizard -->|Optional observer| Jellyfin["Jellyfin"]
```

The proxy routes by hostname or path. It must preserve the admin path, browser origin, cookies and callback query. [Dedicated and shared URLs](ADMIN.md#dashboard-url) use the same backend. A separate hostname provides stronger browser isolation.

## Invitation lifecycle

1. An admin creates a link for an existing user or [provisions a new one](PROVISION.md). The console or CLI displays the private URL once. Admitarr sends no email.
2. After loading the page, the browser removes the invitation fragment from the address bar. Only an explicit acceptance exchanges the secret for a secure, HTTP-only browser cookie. A provisioned guest also receives a one-time Pocket ID sign-in link.
3. [Automatic checks](OPERATIONS.md#read-the-progress-report) run during setup where configured. A guest can also continue manually. Only Pocket ID, Jellyfin and Seerr grant access.
4. The guest can resume until the original deadline. A different browser can use the full link for [instructions only](FAQ.md#recover-an-accepted-invitation) while the invitation is unfinished.
5. Revocation stops access to the wizard. Expired records remain until [cleanup](OPERATIONS.md#storage-and-retention). Manage upstream accounts, login codes and sessions separately.

## Storage and credentials

- Run a single stack on one Linux host. The wizard, dashboard and CLI coordinate access to `/data/state.json` with local file locks. Keep the volume on a local filesystem. Stop all writers for [backup and rollback](RELEASE.md#upgrade-and-rollback).
- With optional readers, the wizard can check whether a Pocket ID passkey exists and observe Jellyfin sessions. Keep account creation credentials on the one-shot operator or [explicitly enable web provisioning](ADMIN.md#enable-provisioning).
- TV Quick Connect codes go from the browser to Jellyfin. The optional Seerr helper runs on the Seerr origin, uses the browser’s own session and reports account identifiers to the wizard. No Seerr API key is required.
- The [home relay](RELAY.md) lets a VPS observe Jellyfin through a private route without holding the native Jellyfin key.

## Build

The Go standard library serves embedded HTML, CSS and JavaScript. The [Dockerfile](../Dockerfile) builds a static executable with the CA bundle and license, then copies just that binary into a non-root `scratch` image. The browser needs JavaScript. There is no frontend build pipeline or external database.

[Security policy](../SECURITY.md) · [Deployment options](NETWORKING.md)
