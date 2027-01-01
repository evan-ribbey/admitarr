# Admitarr roadmap

A guest should be able to open an invitation, find a movie and sign in again tomorrow without calling their host.

## In testing · Guided onboarding for 0.2

| Available in the [guest guide](docs/GUEST.md) | What to check with first-time guests |
| --- | --- |
| Plain-language passkey instructions and help returning from another tab | Can someone who has never used a passkey save one and return to setup? |
| Library confirmation, optional TV pairing and Seerr retries | Can guests recognize a successful sign-in and finish when they only want to watch on their phone? |
| [Custom wording, artwork and link previews](docs/BRANDING.md) | Does the invitation look familiar without showing private details? |

Use the [device checklist](docs/PILOT.md) to test both account types, enlarged text, keyboard navigation and interruptions. Record where people need help before choosing the next changes.

## Next · Let guests choose how to watch

| Priority | Guest experience | Acceptance check |
| --- | --- | --- |
| Watch now | At the library step, offer **Watch on this device** and **Set up my TV**. Explain that Seerr is for requesting something missing. | A phone-only guest can finish without entering a TV code or opening Seerr. Skipped steps stay distinct from completed ones. |
| Pair a TV | Separate **On your TV** from **On your phone**. Show how to find Quick Connect, enter the server address with a remote, and get a fresh code if one expires. | A guest pairs their own TV, recovers from an expired code and recognizes when the TV is ready. Approval stays in Jellyfin. |
| Come back later | Give guests a short, bookmarkable guide for signing in again, adding a TV and requesting a title. Include the regular Jellyfin address. | The guide works after invitation expiry. It contains no invitation token, personal details or account setup link. |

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
