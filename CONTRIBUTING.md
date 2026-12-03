# Contributing to TailSocks Desktop

Thanks for your interest. This is a young project with one maintainer, so small, focused pull requests are the easiest
to review. For a larger change, please open a [discussion](https://github.com/bropines/tailsocks-desktop/discussions) or
an issue first.

Most of the design documents in `docs/` are in Russian. [docs/README.md](docs/README.md) says which ones. Code,
comments, commit messages, issues and pull requests are in English (Russian is fine in discussions).

## Build and check

You need Rust, Go and a C toolchain. [docs/BUILDING.md](docs/BUILDING.md) has the install line for each system and the
full steps (also [in Russian](docs/BUILDING_RU.md)).

```sh
scripts/build.sh                         # first time: checks tools, fetches the Android repo, builds everything
scripts/build-daemon.sh                  # later: only the patched tailscaled and the Go programs
scripts/pre-push.sh                      # the fast gate: format, clippy, go vet, unit tests (a few minutes)
scripts/check.sh                         # everything, also the tests with a real tailscaled
cargo run -p tailsocks-app -- --demo     # the window with invented accounts
```

If something did not run, say "NOT CHECKED" in the pull request instead of leaving it out. Tests use temporary folders and local control servers only: never use a real account, and do
not start TUN or change proxy or system settings on your own computer from a test.

## Development pipeline

GitHub only builds; all testing happens on the maintainers' own computers, and only a clean result is pushed.

1. Make the change in a branch.
2. Check it on the machine that has the affected system: `scripts/pre-push.sh` on macOS (`scripts/pre-push.sh --install`
   makes it the git pre-push hook); the Windows PC for a change that touches Windows; a Linux VM for Linux-only code.
3. Run the integration, leak and TUN tests (`scripts/check.sh`, the leak tests in
   [docs/TEST-PHASE.md](docs/TEST-PHASE.md)) only when the change can affect them: core patches, the layer, proxies, TUN,
   the guard. Docs, UI text and drawing do not need them.
4. Push once. On a push to a branch nothing runs. Pull requests (also from forks), `v*` tags and manual runs start the
   `build` workflow: it builds the five packages and checks that each program starts (`scripts/smoke.sh`).
5. Release: the full check on the three systems (`scripts/vm-check.sh` runs what it can and lists the steps for the rest),
   then a tag. GitHub builds the five packages and drafts the pre-release. Check the assets, then publish
   ([docs/RELEASE.md](docs/RELEASE.md)).
6. The full suites also exist on hosted runners (the `deep` workflow), but only by hand or for a `deep-*` tag, and they may
   be flaky there; our own machines are the gate.
7. A failure only on a hosted runner: read the log once (`gh run view <id> --log-failed`), reproduce it locally, fix, push
   once.

A new test that needs a real daemon, the network, many ports or long timing starts with `integ.Need(t)`
(`go/internal/integ`): it is skipped under `go test -short` (the pre-push gate) and runs in `scripts/check.sh`.

## Code style

- **Logic apart from drawing.** Keep decisions in plain functions with tests, and keep the window code thin.
- **Reach the layer only through the `Backend` trait** (`crates/tailsocks-backend`), so a redesign replaces only the drawing.
- **Modular code.** Smaller modules split by meaning; tables instead of long `match` blocks.
- **Six languages.** Every user-visible text goes into `i18n/` for all of `en`, `ru`, `ja`, `ko`, `zh-CN` and `zh-TW`.
  The tests check that no language is missing a key.
- **Errors are shown with their reason**, never swallowed. Unknown is not "off".
- Format with `cargo fmt` and `gofmt`; `.editorconfig` describes the rest. Line endings are LF (this matters on Windows).

## Core and desktop patches

TailSocks Desktop and [TailSocks for Android](https://github.com/bropines/tailsocks) share one patched `tailscaled`.

- A change to the **core** (patches to `tailscaled`, protection against leaks, the Tailscale version) is made **once, in
  the Android repository**. Here, only the pinned commit in `patches/core.env` changes. Please do not copy a patch into
  this repository.
- `patches/desktop/` is only for what Android does not need. Patches must apply without fuzz.
- Found a bug in the core? Open an issue here with a test that shows it. It will be added to the queue in
  [docs/PARITY.md](docs/PARITY.md).
- A new feature, or one that behaves differently from Android, updates its row in `docs/PARITY.md` in the same commit,
  with the reason for any difference.

## Commits and pull requests

- Commit messages are in English, in the style of `git log`: a short subject saying what the behaviour now is
  (`fix(proxy): keep the port after a restart`), and a body that explains why when it is not obvious.
- One topic per pull request. Fill in the pull request template.
- Do not commit auth keys, tokens, real tailnet or device names, or paths from your own computer.

## Threat model in short

**Trusted:** you, other programs running as you, and the admin who sets the control server. **Not trusted:** other users
of the same computer, devices in the tailnet (their names too) and the internet.

Plain `http://` and `ws://` to loopback, LAN, `100.64.0.0/10`, IPv6 ULA, `*.local`, `*.ts.net` and Docker names are
normal here, not vulnerabilities. Please do not add a block, allowlist, rate limit or other hardening without
discussing it first. Invariants that must never break: traffic never passes through the window; auth keys are never
stored, logged, shown or passed as an argument; nothing that fails or is unknown may open a way around an exit node the
user protected.

## For AI agents

The rules for agents working in this repository are in [CLAUDE.md](CLAUDE.md).

## Security

Report vulnerabilities privately, see [SECURITY.md](SECURITY.md).
