# Admitarr roadmap

**Proposed priorities after v0.1.0** · [Current guest guide](docs/GUEST.md) · [Device checks](docs/PILOT.md)

A guest should be able to open a text from their host, find something to watch and sign in again tomorrow without a call for help. The first milestone ends when the guest can see their Jellyfin library. TV setup and requests can wait.

These are proposals for feedback. The order reflects the steps that block everything else. We’ll revisit it after watching first-time guests use the guide.

## In progress · Help guests reach their library

The 0.2.0 development build adds guided sign-in help, manual library confirmation and [custom guest wording, artwork and invitation previews](docs/BRANDING.md). The examples below describe the intended experience. Real-device checks with first-time guests are still pending.

### 1. Explain what will happen before opening another app

Show a short welcome before accepting the invitation. Explain the purpose of the next screen and how to get back. If the link opened inside a messaging app, offer instructions for opening it in the guest’s usual browser **before** issuing a one-time sign-in link. Never make browser detection a requirement.

> You’re setting up Jellyfin to watch movies and shows. First, you’ll sign in with Pocket ID. Keep this page open so you can come back after signing in.

**Check** · A guest who opens the invitation in a message can explain where they’re going and get back to setup. Previewing the welcome screen leaves the invitation unused.

### 2. Make “I’m not sure” a useful starting point

Introduce the word guests will see on their device, then tell them what to do.

> A passkey lets you sign in without typing a password. When Pocket ID asks you to save one, your device may ask you to use your face, fingerprint or screen lock. Only enter your device PIN in your device’s own prompt.

| Guest situation | What the guide should offer |
| --- | --- |
| New account | **Set up my sign-in** opens the one-time link. Show **Sign in → Add passkey** before the guest leaves. |
| Existing account, unsure about passkeys | **Try signing in** opens Pocket ID. If no passkey works, explain **Other ways to sign in** and email codes when available. |
| Already uses Pocket ID | **Continue to Jellyfin** keeps the short route available. |
| Canceled a prompt or picked the wrong device | **Try again on this device** explains how to reopen the prompt. If a one-time link was already issued, return to the original tab or use account recovery. |

Keep the help on the same screen. Avoid asking guests to identify an account type the invitation already tells us. A saved passkey on the account doesn’t establish that this device can use it.

**Check** · Test both invitation types with and without automatic checks. Cancel a prompt, try again, and return from Jellyfin using **Back**. No one-time link is issued twice. No email option is promised when the host has disabled it.

### 3. Give guests a clear way back from Jellyfin

Before opening Jellyfin, show what success looks like. On return, put the most likely action first. Keep **Back** and manual progress available even if the automatic check is slow.

> Choose **Pocket ID** in Jellyfin. When you see your movies and shows, come back here.

- **I see my library** continues with guest confirmation.
- **I see a password box** helps the guest find the Pocket ID button.
- **I was denied access** explains that the host may need to grant access. Offer a short message they can copy, such as “I signed in to Pocket ID, but Jellyfin says I don’t have access.”
- **I’m signed in as someone else** explains how to switch accounts before approving a device.

**Check** · Returning to the page alone never counts as a successful sign-in. A late automatic response cannot advance a guest twice or interrupt an earlier step they’re reviewing. The dashboard distinguishes guest confirmation from a verified sign-in.

## Then · Let guests choose how to watch

| Priority | Guest experience | Acceptance check |
| --- | --- | --- |
| 4. Watch now | At the library step, offer **Watch on this device** and **Set up my TV**. Explain that Seerr is for requesting something missing. | A phone-only guest can finish without entering a TV code or opening Seerr. Skipped steps stay distinct from completed ones. |
| 5. Pair a TV | Separate **On your TV** from **On your phone**. Show how to find Quick Connect, enter the server address with a remote, and get a fresh code if one expires. | A guest pairs their own TV, recovers from an expired code and recognizes when the TV is ready. Approval stays in Jellyfin. |
| 6. Come back later | Give guests a short, bookmarkable guide for signing in again, adding a TV and requesting a title. Include the regular Jellyfin address. | The guide works after invitation expiry. It contains no invitation token, personal details or account setup link. |

Start with instructions that work across TV clients. Add platform-specific steps only after testing them on real devices. Keep a generic path for guests who don’t know their TV model.

## Later · Make recovery easier for guests and hosts

- **Interrupted setup.** Distinguish “Your progress is saved here,” “You can follow these instructions without saving,” and “Ask your host for a new link.” Give a clear next action for each. Keep one-time credentials bound to the original flow.
- **Host assistance.** Let a guest copy a plain-language description of the problem. Use fixed text without links, codes, account identifiers or raw errors. Let the guest decide whether to send it.
- **Dashboard guidance.** Show what the guest last confirmed, what Admitarr verified and what the host can check next. Separate replacing a guide link from recovering an existing Pocket ID account. Never create a second account as a retry.

## How we’ll decide what works

Run the same tasks against v0.1.0 and the proposed changes using disposable accounts. Start with five people unfamiliar with the setup, covering iPhone and Android, a new account and an existing account. Ask them to “open this invitation and find a movie you could watch.” Let them try before offering hints.

| Task | Proposed target for the first round |
| --- | --- |
| Reach the Jellyfin library | At least four of five without host coaching |
| Cancel a passkey prompt or lose the setup tab | Every participant finds a retry or appropriate help without sharing a secret |
| Return the next day | At least four of five reopen Jellyfin without using their invitation |
| Pair a TV in the next milestone | Test with a remote and phone, including an expired code. Stop if anyone approves an unfamiliar device. |

Record where people hesitate, which words they use and when they ask for help. These are small usability trials, not production metrics. Keep notes anonymous and avoid recordings of sign-in prompts. Fix repeated blockers before adding more integrations.

For every milestone, test keyboard and screen-reader navigation, large text, light and dark themes, slow connections and unavailable upstream checks. Preserve the two-file installation, single Go binary, optional integrations and private Jellyfin routes. No third-party analytics or new service is required.
