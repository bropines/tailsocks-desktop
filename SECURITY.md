# Security policy

## Reporting a vulnerability

Report it **privately** through GitHub: open the **Security** tab of this repository and choose
[Report a vulnerability](https://github.com/bropines/tailsocks-desktop/security/advisories/new). Please do not open a
public issue or discussion, and do not post exploit details.

Say which version (Settings → About), which system and mode (proxy or TUN), and how to reproduce it. TailSocks has one
maintainer: an answer may take a while, but reports are read.

## In scope

- **Leaks around a protected exit node:** traffic that leaves the direct way when the exit node you chose vanishes or its
  state is unknown, and the kill switch of the proxies.
- **Local ports:** a proxy or control port of an account that is reachable by someone who should not reach it (other users
  of the computer, devices in the tailnet, the local network when it was not turned on).
- **Handling of keys:** auth keys or node keys stored, logged, shown or passed as a program argument, and backups that
  contain them.
- The app and its layer: the control protocol and the `tailsocks://` links, the MCP server's token and access levels,
  the admin console lock, and our patches to the Tailscale daemon in `patches/`.
- Known leaks of TUN through hev on macOS are already listed in the [README](README.md#known-limitations); a new way to
  leak is still welcome.

## Out of scope

- Unpatched upstream Tailscale and its servers: report those to Tailscale.
- Headscale, hev, ByeDPI, WinFsp and other third-party code: report those upstream.
- A computer that is already compromised, or an attacker with the same user rights (other programs running as you are
  trusted, see the threat model in [CONTRIBUTING.md](CONTRIBUTING.md#threat-model-in-short)).
- Warnings about builds that are not signed: this is listed in the README.
- Plain `http://` or `ws://` to loopback, the local network, `100.64.0.0/10`, `*.local` or `*.ts.net`.

Only the latest release is supported.
