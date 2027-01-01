[Admitarr](../README.md) / [Docs](README.md) / Integrations

# Pocket ID invitations

| Guest | Use | Lifetime |
| --- | --- | --- |
| Already has a Pocket ID account | [`invite`](OPERATIONS.md) | 72 hours |
| Needs a new Pocket ID account | [Dashboard provisioning](ADMIN.md#enable-provisioning) or the `provision` CLI command | 4 hours by default in 0.2.0 (24 hours in 0.1.0) |

Copy the link when it appears and send it privately. Admitarr shows it only once and does not send email.

## Does the guest need the Jellyfin group?

**Guests can accept the invitation without group membership.** Jellyfin access depends on the Pocket ID OIDC client and Jellyfin Security policies. Check both before sending a link.

- **Existing account** — Add the user to the required group in Pocket ID before sending the link. `invite` never checks or changes membership. Passing a Pocket ID UUID enables the optional passkey check only. Setting `ADMITARR_POCKET_GROUP_ID` does not grant access to existing users.
- **New account** — `provision` requires a group UUID, assigns it during creation and verifies the returned group before requesting a login code. Choose a non-admin group allowed by your Jellyfin policy. Never use provisioning to repair an existing account.

For browser-based management, see the [admin console](ADMIN.md). Its optional provisioning feature uses the same operator file and group.

## Prepare the credentials

Complete the [quick start](QUICKSTART.md). Use the same release, local data directory and Pocket ID origin for the operator and wizard. Stop older writers before upgrading.

| Role | Pocket ID scopes | Host file |
| --- | --- | --- |
| One-shot operator or dashboard with provisioning enabled | `users:write` and `users:login-codes` | `./secrets/operator` |
| Optional wizard reader | `users:read` | `./secrets/pocket` |

1. Create a non-admin group allowed by Jellyfin Security. Check its permissions across **all** OIDC clients.
2. Set `ADMITARR_POCKET_GROUP_ID` in `.env` to the group UUID.
3. Put each key alone in its file. Restrict access to the appropriate service account, UID 65532 in the supplied containers.

> [!WARNING]
> Never mount the operator key in the wizard. The reader key also has directory-wide read access. Store both keys in files outside the image. Only the paths belong in environment variables.

## Check for a passkey

This step is optional. Detection requires both a reader key and a guest account UUID. Provisioning saves the UUID automatically. For an existing user, supply it in the dashboard or [invite command](OPERATIONS.md#manage-invitations). Without both, the guest advances manually.

Merge these keys into the existing `admitarr` service in your local `compose.yaml`. Preserve the other environment entries and volume mounts.

```yaml
services:
  admitarr:
    environment:
      ADMITARR_POCKET_KEY_FILE: /run/secrets/pocket
    volumes:
      - ./secrets/pocket:/run/secrets/pocket:ro
```

Recreate the wizard and check a known test account.

```bash
docker compose up -d --wait
docker compose exec -T admitarr /admitarr doctor POCKET_UUID
```

For a private CA, mount a PEM file and set `ADMITARR_CA_FILE` to its container path on every service that needs it, including the operator.

## Generate an invitation

To use a browser, [enable dashboard provisioning](ADMIN.md#enable-provisioning) and select **Create a new account**. The dashboard takes a lifetime in whole minutes.

For CLI provisioning, the default `compose.yaml` includes the one-shot operator. For the **bridge source** example only, append `examples/bridge/compose.provision.yaml` to your [Compose files](../examples/README.md#optional-overlays). For that source example, run `docker compose --profile operator build operator` first.

```bash
docker compose run --rm --no-deps operator provision \
  -username alex -first Alex -last Example \
  -email alex@example.org -ttl 1h
```

- `-username` requires 1–50 characters. Start and end with a letter (A–Z, a–z) or digit. In between, you can also use `.`, `_`, `@` and `-`. Names and email depend on your server’s policy. The email starts unverified.
- Choose a lifetime between `1m` and `72h` in whole seconds. It applies to the invitation and Pocket ID login code.
- Share the **entire URL**, including the fragment after `#`. Anyone holding an unused link can sign in as the new guest. Avoid shared logs and link shorteners.

Send the [guest walkthrough](GUEST.md) with the invitation. With a reader configured, the wizard advances when Pocket ID reports a credential for the new UUID.

## Recover a partial setup

| What happened | Safe next step |
| --- | --- |
| Create request timed out | Inspect Pocket ID using the UUID reported by the operator. Avoid retrying blindly. |
| User exists but login code or storage failed | Check the account, group and outstanding codes. If appropriate, issue a fresh link through Pocket ID and use an existing-account invitation. |
| Pocket ID tab did not open | Allow pop-ups and choose **Try opening setup again** in the original tab before reloading or moving on. This cannot renew a used code. |
| Guest reloaded before opening Pocket ID | Check whether enrollment already finished. The wizard cannot replay a one-time login link. |
| Link went to the wrong person | Revoke the invitation and address the account, codes and sessions in Pocket ID immediately. |

<details>
<summary>How the one-time handoff works</summary>

Before creating a non-admin user, Admitarr checks local writes and estimates the space needed for the invitation. It checks the returned UUID, identity, enabled state and exact group before requesting a code. It never looks up a replacement account by name on failure.

The invitation fragment carries a random key. The snapshot holds the code encrypted with AES-GCM and bound to the invitation, account and Pocket ID origin. Acceptance consumes the ciphertext. The accepting browser tab holds the code in memory for opening Pocket ID’s `/lc/` path. Suppress logs for this path. [Protect restored snapshots](RELEASE.md#upgrade-and-rollback).

</details>

<details>
<summary>Compatibility notes</summary>

The initial test used an isolated Pocket ID 3.5.0 instance, temporary administrative key, local TLS, Chromium and a virtual WebAuthn authenticator. Verify the narrower scopes on your server. Unexpected response formats are rejected.

[REST reference](https://pocket-id.org/docs/api/endpoints) · [Login links](https://pocket-id.org/docs/setup/user-management)

</details>
