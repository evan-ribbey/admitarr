# Contributing to Admitarr

Use synthetic names, example domains and disposable accounts. For sensitive findings follow [SECURITY.md](SECURITY.md). Keep private Compose overrides, credentials, state, archives and personal screenshots out of commits, CI output and issues.

## Local verification

Use a Linux checkout with Go 1.25.5+, a C compiler for the race detector, Python 3.10+, Node.js, Bash, GNU tar and jq. Run these checks from the project root.

```sh
gofmt -w license.go cmd internal
go vet ./...
go test -race ./...
node --check internal/theme/theme.js
node --check internal/admin/assets/console.js
node --check internal/web/assets/app.js
node --check internal/web/bridge/connect.js
python3 tests/repository.py
bash tests/release.sh
bash tests/restore.sh
CGO_ENABLED=0 go build -o /tmp/admitarr ./cmd/admitarr
/tmp/admitarr license | cmp - LICENSE
```

Run the [browser rehearsal and Docker checks](docs/PILOT.md) for changes to the UI, integrations, storage or packaging. Include a test for failures as well as success. Check narrow phones, desktop, all three theme settings, keyboard navigation, retries and interrupted sessions. Keep visual examples free of live guest details.

Before your first commit, check which author address Git will publish. Use a GitHub noreply address if you want to keep your email private. The repository check counts non-noreply addresses without logging them. It also checks tracked files and local documentation links.

The Verify workflow runs Gitleaks on fetched Git history and govulncheck on the Linux application and Windows relay. The application ships without these tools. Keep scanner output redacted and fix findings before publication.

## Run locally on Linux

Export the four HTTPS origins from the [quick start](docs/QUICKSTART.md#2-set-the-guest-addresses) and set `ADMITARR_DATA` to an existing private local directory. Run `/tmp/admitarr serve` behind a local HTTPS reverse proxy. For a host proxy set `ADMITARR_LOOPBACK_ONLY=true` before starting the server. Otherwise restrict port 8484 to the proxy. Use the configured `ADMITARR_URL` in your browser for secure cookies and origin checks.

## Design constraints

- Keep the Linux runtime a single non-root executable with embedded assets, trust roots and the license. Explain the need for any new dependency.
- Keep administration in the CLI and separate admin process. No operator secrets in the guest app. Never turn checklist evidence into authorization.
- Keep integration failures recoverable. Do not retry provisioning or issue login codes against guessed identities.
- Keep automated tests isolated from real upstream services. Verify state compatibility and rollback behavior when changing the snapshot.
- Describe the change, test coverage and deployment impact in the pull request. Leave VERSION changes to release preparation.
