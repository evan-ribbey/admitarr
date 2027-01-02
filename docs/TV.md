[Admitarr](../README.md) / [Docs](README.md) / Integrations

# TV pairing

Guests can use Quick Connect even without automatic detection. The [guest walkthrough](GUEST.md#3-connect-a-tv) covers the on-screen steps.

## Pair a TV

1. Finish Jellyfin sign-in in a browser. For automatic detection, look for `oidc-session` in the [operator listing](OPERATIONS.md).
2. Open Jellyfin on the TV. Enter the server address shown in Admitarr and select **Quick Connect**.
3. Enter the six characters in the wizard. Choose **Review in Jellyfin** and approve only your own TV’s code.
4. Open a library on the TV, then return to setup. Choose **My TV is connected** if needed.

**Adding a second TV?** After automatic detection, choose **Connect another TV** on the Seerr step. With manual setup, approve each TV before choosing **My TV is connected**. Start each attempt with a fresh code.

## What counts as connected?

| Stage | What the observer needs |
| --- | --- |
| Before pairing | A matched Jellyfin user and a baseline of existing sessions |
| Approval | One fresh Quick Connect approval and a matching new TV session |
| Activity | The same session reports later activity after the initial sample and approval |

Approval creates a session before the TV necessarily receives its credentials. Later activity is a useful signal, but only the guest can confirm what appeared on the screen.

| Client | Detection |
| --- | --- |
| Android TV, Roku, webOS, Tizen | Recognized when the client identifies itself clearly |
| Apple TV | Requires an explicit tvOS client name or device type |
| Jellyfin Web, Seerr, ambiguous Swiftfin | Manual confirmation |

<details>
<summary>Matching rules and privacy</summary>

- The browser sends the code to Jellyfin Web in its URL fragment. The wizard API receives a start action without the code, so it cannot verify which specific code was approved. Avoid overlapping approvals on one account.
- One observation per user runs for up to five minutes. The visible tab polls about every three seconds and checks again on return.
- The plugin event must be `quickconnect` with result `Bypassed` or `2` for the enabled non-admin user. The device must match. Concurrent approvals, blocked logins, old sessions and changing session IDs can require confirmation.
- The snapshot retains digests during observation and platform labels afterward. Labels count detections, not unique devices. The wizard never receives raw device or session IDs in the browser.
- Confirmation or skip ends observation. [Read the evidence labels](OPERATIONS.md#read-the-progress-report).

</details>

[Device tests](PILOT.md) · [Jellyfin Quick Connect](https://jellyfin.org/docs/general/server/quick-connect/) · [Server behavior](https://github.com/jellyfin/jellyfin/blob/master/Emby.Server.Implementations/QuickConnect/QuickConnectManager.cs) · [Plugin events](https://github.com/ZL154/JellyfinSecurity/blob/main/src/Jellyfin.Plugin.TwoFactorAuth/Services/AuthenticationEventHandler.cs)
