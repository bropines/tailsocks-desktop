<p align="center">
  <img src="packaging/icon/1024.png" alt="TailSocks Desktop icon" width="128" height="128" />
</p>

<h1 align="center">TailSocks Desktop</h1>

<p align="center">
  <strong>Several Tailscale accounts at once, as local SOCKS5 and HTTP proxies. No administrator rights.</strong>
</p>

<p align="center">
  <strong>English</strong> | <a href="README_RU.md">Русский</a>
</p>

<p align="center">
  <a href="https://github.com/bropines/tailsocks-desktop/releases"><img src="https://img.shields.io/badge/release-0.1.0--alpha.1-orange?style=for-the-badge&logo=github&logoColor=white" alt="Release: 0.1.0-alpha.1 (pre-release)" /></a>
  <img src="https://img.shields.io/badge/platforms-macOS_%C2%B7_Windows_%C2%B7_Linux-blue?style=for-the-badge" alt="Platforms: macOS, Windows, Linux" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-BSD_3--Clause-orange?style=for-the-badge" alt="License: BSD 3-Clause" /></a>
  <a href="https://github.com/bropines/tailsocks"><img src="https://img.shields.io/badge/also_for-Android-3ddc84?style=for-the-badge&logo=android&logoColor=white" alt="TailSocks for Android" /></a>
</p>

<p align="center">
  <a href="https://github.com/bropines/tailsocks-desktop/releases"><img src="https://img.shields.io/badge/%E2%AC%87_Download-Releases-2ea44f?style=for-the-badge&logo=github&logoColor=white" alt="Download from Releases" /></a>
</p>

> **Alpha.** This is the first public version, and it is a pre-release. Things may break or change.
> Please do not rely on it where a failure would be dangerous, and report what you find in the
> [issues](https://github.com/bropines/tailsocks-desktop/issues). [Known limitations](#known-limitations) are listed below.

---

## What is it

TailSocks Desktop is a client for [Tailscale](https://tailscale.com/) and [Headscale](https://headscale.net/) networks on
macOS, Windows and Linux. It is a separate program from the official client, and a sibling of
[TailSocks for Android](https://github.com/bropines/tailsocks).

- **Several accounts at the same time.** Each account is its own node, with its own SOCKS5 and HTTP proxy on `127.0.0.1`.
  Only the programs that you point at a proxy go through that tailnet; everything else is untouched.
- **No administrator rights.** The proxy mode needs no driver, no VPN permission and no system service.
- **Optional TUN.** Planned in two flavours, native and through hev, for sending the whole computer through a tailnet.
  In this alpha it is hidden and off (see [Known limitations](#known-limitations)).
- **Files.** Taildrop to send and receive. Taildrive with a built-in file browser, and an optional "mount as a disk".
- **DNS through the proxy.** Names that a program hands to `socks5h://` or to the HTTP proxy are resolved by the
  account's own Tailscale resolver (MagicDNS, split DNS, the exit node's DoH), not by your system DNS.
- **Exit node protection.** A kill switch for the proxies: if the exit node you chose vanishes, traffic does not
  quietly leave the direct way.
- **Tray and quick toggles.** Turn accounts on and off, connect, choose an exit node, all from the tray menu.
- **MCP for AI agents.** An optional server with a token and four access levels.
- **Admin console.** The Tailscale and Headscale admin API in the app, with a policy editor. Experimental.
- **Widgets on macOS.** WidgetKit widgets and Shortcuts actions. Written, but not yet run on a real Mac.

<!-- TODO(screenshots): add images here (docs/screenshots/*.webp), for example: the home screen with account tiles,
     the devices list, the Taildrive file browser, the tray menu. Do not add binary files until they are chosen. -->

## Screenshots

*Coming soon.* The look of this alpha is temporary, and a redesign is planned. Until screenshots are added, you can see
the window with invented accounts by running `cargo run -p tailsocks-app -- --demo` from a source checkout.

---

## Known limitations

This is an honest list, not a polished one.

| Area | What to know |
|---|---|
| Signing | Builds are **not signed**. macOS has an ad hoc signature without Apple notarization; Windows has no signature. Gatekeeper and SmartScreen will warn you. |
| Real-account testing | The packaged alpha has not yet been tested with a real account. Browser sign-in on Headscale has not been tested either. |
| Windows 10 | **Not tested.** Windows 11 has had builds, automatic tests and demo snapshots only. |
| Disks on Windows | "Mount as a disk" needs [WinFsp](https://winfsp.dev), which you install yourself. TailSocks does not ship it. |
| TUN | Hidden and off. TUN through hev on macOS is only tested in a virtual machine and **has a known leak**: programs that bind themselves to a network interface, your connections to the local network, and UDP flows opened before TUN was turned on go around the tunnel. |
| ByeDPI and hev on Windows and Linux | Every package now includes ByeDPI and hev, but on Windows and Linux they were only built, never run: runtime NOT CHECKED. |
| Linux and Windows | The window was not checked with a real account there. Linux arm64 and macOS Intel are built in the release workflow but have never been run. |
| Updates | The app only tells you about a new version. It does not install it. |

The full, current status of every feature is in [docs/PARITY.md](docs/PARITY.md) (in Russian).

---

## Download and install

Download the archive for your system and `SHA256SUMS` **from the same release page**, and compare the checksum. It shows
that the file is not damaged, but it does not prove who made it.

| System | Archive |
|---|---|
| macOS, Apple silicon | `darwin-arm64` |
| macOS, Intel | `darwin-amd64` |
| Windows, x64 | `windows-amd64` |
| Linux, x64 / arm64 | `linux-amd64` / `linux-arm64` |

<details>
<summary><strong>macOS</strong> (Gatekeeper on first run)</summary>

1. Unpack the archive and drag `TailSocks.app` to **Applications**. Open it from there.
2. The app has only an ad hoc signature and no Apple notarization, so Gatekeeper will first **block** the downloaded copy.
   Whether to open it anyway is your decision. [What this means, from Apple](https://support.apple.com/102445).
3. If you decide to open it: try to open the app once, then go to **System Settings → Privacy & Security** and use
   **Open Anyway** for TailSocks. Do not turn off system protection for TailSocks.

macOS 13 or newer. These steps were not tested with the packaged alpha.
</details>

<details>
<summary><strong>Windows</strong> (SmartScreen)</summary>

1. Unpack the **whole** archive into a permanent folder and run `tailsocks-desktop.exe`.
2. There is no signature, so SmartScreen may warn you or refuse to start the program.
   [What SmartScreen is](https://learn.microsoft.com/windows/security/operating-system-security/virus-and-threat-protection/microsoft-defender-smartscreen/).
   If the system does not let you run the program, do not run it.
3. For "Mount as a disk", install [WinFsp](https://winfsp.dev) yourself.

The window needs OpenGL. Windows 11 x64 is the target; Windows 10 is not tested.
</details>

<details>
<summary><strong>Linux</strong> (archive, tray, menu entry)</summary>

1. Unpack the **whole** archive into a permanent folder and run `./tailsocks-desktop`.
2. `./menu.sh add` adds TailSocks to your application menu (for you only, no administrator rights). Repeat `add`
   after moving the folder. `./menu.sh remove` removes it.
3. Packages are built on Ubuntu 22.04 and need **glibc 2.35 or newer**, and OpenGL for the window.
4. The tray icon appears only if your desktop shows tray icons. On GNOME this usually needs an AppIndicator extension.

Tested (build, tests, demo) on Fedora and Ubuntu with KDE, GNOME, Sway and XFCE.
</details>

Do not run the `tailscaled` from the package yourself. TailSocks starts it with the settings it needs (proxy mode, no log
upload), and without them it behaves differently.

---

## Quick start

1. Open TailSocks and **add an account**: sign in with a link in the browser, or with an auth key. Choose Tailscale or
   your own Headscale server.
2. Turn the account on. It gets its own proxy ports, shown on its card. By default they listen on `127.0.0.1` only.
3. Point a program at the proxy, for example:

   ```sh
   curl --proxy socks5h://127.0.0.1:PORT http://your-device.your-tailnet.ts.net/
   ```

   Use **`socks5h`** (with the `h`), not `socks5`, so that the program sends the *name* to the proxy and the tailnet
   resolves it. With plain `socks5` the name would be resolved by your system DNS and would not find tailnet devices.
   The HTTP proxy works the same way: `--proxy http://127.0.0.1:PORT`.
4. Add more accounts the same way. Each gets different ports and a separate tailnet.

The ports of an account never change by themselves. Access to the proxy from your local network is off by default and
needs a password and your explicit choice.

---

## Compared with the official Tailscale client

| | Official client | TailSocks Desktop |
|---|---|---|
| Connect to several tailnets **at once** | One active at a time | Yes, one node per account |
| Local SOCKS5 and HTTP proxy per account | Not in the app | Yes |
| Works without administrator rights or a system VPN | No, it installs a system service | Yes, in the proxy mode |
| Only chosen programs use the tailnet | Whole system | Yes, those pointed at a proxy |
| Taildrop | Yes | Yes |
| Taildrive | Yes | Yes, with a file browser and "mount as a disk" |
| Exit nodes | Yes | Yes, with a kill switch for the proxies |
| Headscale | Yes, with a setting | Yes |
| Tray quick toggles | Yes | Yes, plus Dock menu and Windows Jump List |
| Admin console in the app | Web only | In the app, experimental |
| MCP server for AI agents | No | Yes, optional, off by default |
| Unsigned, young, alpha | No | **Yes** |

The official client is the better choice if you want the whole computer on one tailnet with minimal fuss and a signed,
mature app. TailSocks is for the case where you want several tailnets, or only some programs, without elevated rights.

<details>
<summary>More features (most are experimental and off by default)</summary>

Turn them on in **Settings → Experimental**. The packaged alpha was not tested with them.

- The [MCP server](docs/MCP.md) (in Russian): token only, four levels (read, ask about every change, ask about dangerous
  ones, full access). It opens no port.
- Admin console for Tailscale and Headscale, with a policy editor and templates. The token may be kept in the system
  store (Keychain, Credential Manager, Secret Service) if you choose.
- Managing phones and TVs, and (after pairing) this computer. Sign in a TV with a QR code.
- TailCat (tunnels without an account), Serve and Funnel, Tailscale Services, WebDAV for other programs, offering an exit
  node and subnets, Tailnet Lock, SSH.
- Wake-on-LAN through a device of the tailnet, proxies in the local network, network maps, ping, network and DNS checks,
  encrypted settings backups without node keys, `tailsocks://` links (not on Windows), a PAC file and trusted networks.
- Confirming protection changes with Touch ID, Windows Hello or the system password.
- ByeDPI: bundled in every package (on Linux and Windows built but not yet run, NOT CHECKED). You can still choose your own program.
- Languages: English, Russian, Japanese, Korean, Chinese (simplified and traditional).
- The `tailsocks` command-line tool.
</details>

---

## Running, stopping and where your data lives

- **Accounts keep running after you close the window or quit.** To stop everything, choose "Stop all accounts and quit"
  in the tray, or run `tailsocks shutdown --stop-accounts`. On macOS the command is in `TailSocks.app/Contents/MacOS`,
  elsewhere in the program folder. The answer should be `TailSocks is off, and so are its accounts.`
- **Start at login** is off by default.
- **The system proxy** is changed only after you confirm. Quitting or uninstalling does **not** restore the old settings:
  first press "Restore previous settings" on the Programs page.
- **Data** (including node keys): macOS `~/Library/Application Support/TailSocks`, Windows `%APPDATA%\TailSocks`, Linux
  `$XDG_CONFIG_HOME/TailSocks` (usually `~/.config/TailSocks`). Show it to nobody. Received files go to your downloads
  folder, in `TailSocks/ACCOUNT`.

## Updates

The app only tells you about a new version; it does not install it. Alphas and betas are marked as pre-releases on
GitHub. An alpha or beta looks for pre-releases by itself. A stable version finds them only if you turn on
**Settings → Updates → Beta versions**.

1. Restore the system proxy if you turned it on, and stop all accounts as above.
2. Rename the old folder (on macOS, `TailSocks.app`) and put the new version in its place. Do not mix files from two
   versions. Your data is stored separately and stays.
3. On Linux, run `./menu.sh add` again. Open the new version and check that "Start at login" starts it. Then delete the old
   copy.

<details>
<summary>Uninstall</summary>

First, on **every** system: restore the system proxy, turn off "Start at login", and, if you are removing it for good,
sign out of the accounts. **Then** stop them all. A device entry may remain in your tailnet's admin panel; delete it there.
After that:

- **macOS:** delete `TailSocks.app`.
- **Windows:** delete the program folder. If it is busy, accounts are still running.
- **Linux:** run `./menu.sh remove`, **then** delete the program folder.

Data stays. To delete the keys and settings too, delete the data folder. This cannot be undone. Received files are
deleted separately.
</details>

---

## Building from source

Install Go, Rust and a C compiler (the exact lines per system are in [docs/BUILDING.md](docs/BUILDING.md#quick-build)), then:

```sh
git clone https://github.com/bropines/tailsocks-desktop && cd tailsocks-desktop
scripts/build.sh            # checks your tools, builds everything, makes a package in build/package
cargo run -p tailsocks-app -- --demo   # optional: the window with invented accounts
```

`scripts/build.sh --check` also runs the lint and tests; `--full` also builds ByeDPI, hev and the macOS widgets.

Everything else, including packaging per system and the pinned Tailscale patches, is in
[docs/BUILDING.md](docs/BUILDING.md) ([in Russian](docs/BUILDING_RU.md)). Release steps: [docs/RELEASE.md](docs/RELEASE.md). What is done:
[docs/PARITY.md](docs/PARITY.md). Changes: [CHANGELOG.md](CHANGELOG.md).

All documents: [docs/README.md](docs/README.md) (most are in Russian). Want to help? See [CONTRIBUTING.md](CONTRIBUTING.md).

---

## Privacy and security

To report a vulnerability privately, see [SECURITY.md](SECURITY.md).

**Who is trusted.** You, other programs running as you, and the admin who sets your control server. **Not trusted:** other
users of the same computer, devices in your tailnet (their names too) and the internet.

In plain words:

- **Traffic never passes through the TailSocks window.** The `tailscaled` daemons carry it. They outlive the window, so a
  crash of the app does not cut your connections.
- **Keys are never stored, logged or shown.** Auth keys are not passed as a program's argument either. Node keys live in
  the data folder; do not share it.
- **No telemetry.** TailSocks sends no logs to Tailscale and has no statistics or crash reports. A side effect: tailnets
  that *require* data plane audit logs will refuse to connect.
- **What leaves your computer:** your login server (Tailscale or yours) gets what a node needs to work: keys, addresses,
  device name, system, version and a TailSocks marker. Other devices of the tailnet see the name, system and addresses.
  STUN and DERP servers from your network settings see your IP address. The app asks `api.github.com` about new versions
  (can be turned off) and fetches policy templates from `bropines.github.io` only when you ask.
- **Unknown is not "off".** The app shows the state that `tailscaled` reports, not what you last clicked, and shows errors
  with their reason.
- **Local ports of an account are closed to the tailnet,** and nothing that fails or is unknown opens a way around an exit
  node you chose to protect.

<details>
<summary>The complete list: what is sent where</summary>

- **Login server:** as above. If the address of the login server cannot be found, `tailscaled` may ask Tailscale's DERP
  servers, also for Headscale; they see the server name and your IP address.
- **DNS:** TailSocks sets no servers of its own by default. With the kill switch on and none set, the fallbacks are
  `1.1.1.1` and `8.8.8.8`.
- **Admin console** talks to `api.tailscale.com` or to your Headscale, and in the background if you enable background
  checks. **TailCat and TV sign-in**, after your confirmation, may contact `tailcat.dev` and relays.
- **Everything else stays on the computer:** the MCP server talks to its client over stdin and stdout and opens no port,
  its token is stored as a hash, Wake-on-LAN goes through a device of your tailnet, and admin tokens and passwords are
  kept in memory only by default.

Sites and devices that you reach through the proxy, and your exit node, see those connections as usual.
</details>

---

## Relation to TailSocks for Android

[TailSocks for Android](https://github.com/bropines/tailsocks) and this app are two programs that share one **patched
`tailscaled`** core: the same patches, the same protections against leaks. The Android repository is where core patches
are made, and this repository pins the Android commit they come from (`patches/core.env`) and adds only what the desktop
needs. Behaviour and tests are carried over, not Kotlin code. The versions of the two apps are independent; release
notes here name the Android version of the patches. Where the two differ, and why, is tracked in
[docs/PARITY.md](docs/PARITY.md).

---

## Credits and licence

| | |
|-|-|
| **App and patches** | [Bropines](https://github.com/bropines) |
| **Core engine** | [Tailscale Inc.](https://github.com/tailscale/tailscale), BSD-3-Clause |
| **TUN engine (via hev)** | [heiher/hev-socks5-tunnel](https://github.com/heiher/hev-socks5-tunnel), MIT |
| **DPI bypass** | [hufrea/byedpi](https://github.com/hufrea/byedpi) |
| **Android networking patches that started it all** | [Asutorufa](https://github.com/Asutorufa/tailscale) |
| **System logos** | [Simple Icons](https://simpleicons.org/), CC0 |
| **Fonts** | Cantarell and Noto Emoji, SIL Open Font License |
| **Disk mounting on Windows** | [WinFsp](https://winfsp.dev), installed by you and not bundled; loaded through cgofuse (MIT) |
| **AI assistant** | [Claude](https://claude.com/claude-code) by Anthropic, in Claude Code |

Licensed under the **BSD 3-Clause** License, see [LICENSE](LICENSE). The licences of third-party programs are in the
package, in the `licenses` folder, and in the app.

*Tailscale, Taildrop, Taildrive, MagicDNS and Funnel are trademarks of Tailscale Inc. This project is independent and is
not affiliated with Tailscale Inc.*
