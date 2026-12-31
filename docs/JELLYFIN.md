[Admitarr](../README.md) / [Docs](README.md) / Integrations

# Jellyfin sign-in detection

The observer looks for a new Pocket ID sign-in and a matching Jellyfin Web session. Leave it disabled for manual setup. The guest still signs in directly to Jellyfin.

## Choose a route

| Location | Setup |
| --- | --- |
| VPS with a private link home | Use the [Tailscale settings](NETWORKING.md). Skip the direct key mount below. |
| LAN with a private HTTPS gateway | Configure the gateway origin and credential below. |
| Direct Jellyfin API | Use only if you accept storing a potentially administrative key on the wizard. |

> [!WARNING]
> In direct mode, omitting `ADMITARR_JELLYFIN_API` sends observer requests to the guest Jellyfin origin. Keep the observer private if that address is public.

## Prepare Jellyfin Security

1. Find a successful Pocket ID event in the audit log. Copy the part after `oidc:` or `oidc_primary:`, preserving case.
2. Synchronize the clocks on both hosts.
3. For newly provisioned users, preserve the exact Pocket ID username in Jellyfin and restrict sign-in to a trusted guest group. For different mappings, use a pinned invitation.

## Configure a direct HTTPS endpoint

Save the observer credential in `./secrets/jellyfin`, readable by UID 65532. A restricted gateway can keep the native key on the home network.

In the default host file, remove the optional observer bind targeting `/run/secrets/jellyfin` and the five environment entries that reference `ADMITARR_TAILSCALE_FILE` before configuring direct access. Merge the following settings into the wizard service in your local `compose.yaml`. Replace the provider and API origin. Preserve your other settings and mounts.

```yaml
services:
  admitarr:
    environment:
      ADMITARR_JELLYFIN_KEY_FILE: /run/secrets/jellyfin
      ADMITARR_JELLYFIN_PROVIDER: pocket-id
      ADMITARR_JELLYFIN_API: https://observer.example.com
    volumes:
      - ./secrets/jellyfin:/run/secrets/jellyfin:ro
```

Use an HTTPS origin without a path. For a private CA, mount its PEM file and set `ADMITARR_CA_FILE` to the container path. The observer verifies TLS, refuses redirects and limits responses to 4 MiB each.

## Verify access

```bash
docker compose up -d --wait
docker compose exec -T admitarr /admitarr doctor
```

The doctor checks access and response structure for exactly three reads.

| GET route | Required information |
| --- | --- |
| `/TwoFactorAuth/AuditLog?limit=100` | Recent Jellyfin Security events |
| `/Users` | User IDs, names and administrator and disabled flags |
| `/Sessions` | Session IDs, users, devices, clients and activity times |

If the audit endpoint requires additional authentication, keep the step-up policy enabled. Use guided mode. To disable the observer, remove the credential and its settings together.

## Test a fresh login

| Account | Invitation |
| --- | --- |
| New Pocket ID user | [Provision the user](PROVISION.md). Automatic matching requires a new Jellyfin account with the same username. |
| Existing user | Verify the Jellyfin UUID separately and [pin it on the invitation](OPERATIONS.md). Compact and hyphenated IDs work. |
| Already signed in | Confirm the library manually. No sign-out required. |

Reach **step two** before signing into Jellyfin Web in a fresh browser. Return within five minutes. A successful match advances to TV setup and records `oidc-session`. An unrelated login should leave the wizard waiting.

<details>
<summary>How account matching works</summary>

- A new username must be absent from the baseline. For an existing account, supply the verified Jellyfin user ID. A Pocket ID UUID alone cannot identify a Jellyfin session.
- The observer requires exactly one fresh `oidc:<provider>` event with `Bypassed` or `2`, or `oidc_primary:<provider>` with `Success` or `0`.
- A new Jellyfin Web session must match by user UUID, username and device. Activity must be at least as recent as the relevant sign-in. Incomplete challenges, stale sessions, ambiguous matches and disabled or admin accounts cannot complete the check.
- Checks run about every three seconds while visible and on return to the tab. A short cache shares reads. The temporary baseline stores the time, API origin, provider and identifier digests. Advancing clears it. If the baseline cannot fit in [local storage](OPERATIONS.md#storage-and-retention), the guest can continue manually.
- Another browser using the same account can produce the same signal. Keep access control in Jellyfin.

</details>

[Next · TV pairing](TV.md) · [Jellyfin Security](https://github.com/ZL154/JellyfinSecurity) · [Session API](https://github.com/jellyfin/jellyfin/blob/master/Jellyfin.Api/Controllers/SessionController.cs)
