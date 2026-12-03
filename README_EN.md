# TailSocks Desktop

[Русский](README.md)

A client for Tailscale and Headscale networks on macOS, Windows and Linux. Each account has its own SOCKS5 and HTTP
proxy on `127.0.0.1` (by default; access from the local network needs a password and your choice). **Only programs that
use these proxies** go through the Tailscale network. It needs no
administrator rights. It is a separate program, similar to [TailSocks for Android](https://github.com/bropines/tailsocks).

**This is an alpha (v0.1.0-alpha.1) of the proxy mode.** It is the first public version: something may not work, break or
change. TUN, which would send the traffic of the whole computer, is off. Do not rely on it where a failure would be
dangerous. Please report what you find in the issues of this repository.

- **It has (the main part, the proxy mode):** several accounts at once, devices, exit nodes, a kill switch for the
  proxies, sending and receiving files (Taildrop), login with a link or a key, Tailscale and Headscale, diagnostics, a
  tray icon (if the system shows one), the `tailsocks` command, a PAC file and trusted networks, and the languages
  Russian, English, Japanese, Korean and Chinese (simplified and traditional).
- **New and tested the least.** Many features are experimental and **off by default** (turn them on in "Settings →
  Experimental"; the finished packages were not tested with them):
  - the [MCP server](docs/MCP.md) (in Russian) for AI agents: only with a token, four levels (read, ask about every
    change, ask about dangerous ones, full access), and it opens no port;
  - the admin console of Tailscale and Headscale with the policy editor and policy templates; the token can,
    if you choose, be kept in the system's store (Keychain, Credential Manager, Secret Service);
  - managing phones and TVs and (after pairing) this computer, and signing in a TV with a QR code;
  - TailCat (tunnels without an account, also UDP, the address as a QR code), Serve and Funnel, Tailscale Services,
    Taildrive and WebDAV, offering an exit node and subnets, Tailnet Lock, SSH;
  - Wake-on-LAN through a device of the tailnet, proxies in the local network, network maps, pings, the network test
    and DNS, encrypted copies of the settings without node keys, `tailsocks://` links (not on Windows);
  - confirming changes to protection with Touch ID, Windows Hello or the system password (optional);
  - ByeDPI: only in the macOS packages. On Linux and Windows it needs your own program.
- **Not yet:** TUN for normal use (it is hidden and off), installers, and installing updates from the app (it only tells you).

## Systems
| System | What was tested |
|---|---|
| macOS 13 or newer, Apple silicon | login with a key, traffic, files, exit node and kill switch with a real Headscale. Not the window with an account, sleep or a change of network |
| macOS, Intel | built by the release workflow only; not run on a real Intel Mac |
| Windows 11 x64 | the build, automatic tests and pictures of the demo. Not real accounts, the tray or notifications. Windows 10 was not tested |
| Linux x64 | the build, tests and the demo on Fedora 45 and Ubuntu 26.04 (KDE, GNOME, Sway, XFCE). Not the window with an account, the tray, notifications or files. The proxy mode was tested for leaks in a virtual machine, with an earlier build |
| Linux arm64 | built by the release workflow only; not run |

**The finished packages of this alpha have not been tested with a real account yet.** Neither has login through a browser
on Headscale. The window needs OpenGL. Without it, Windows should show a message with the reason, but this was not
tested yet. The Linux packages are built on Ubuntu 22.04 and need glibc 2.35 or newer.

**Known limitations of this alpha.**
- The packages are **not signed**: macOS has only an ad hoc signature and no notarization, and Windows has no signature,
  so Gatekeeper and SmartScreen will warn you.
- **Windows 10 was not tested**; Windows 11 only with automatic tests and pictures of the demo.
- "Connect as disk" on Windows needs **WinFsp**, which you install yourself from [winfsp.dev](https://winfsp.dev).
- ByeDPI is only in the macOS packages. TUN via hev is in the macOS and Linux packages, not in the Windows one.
- TUN via hev on macOS (hidden, tested only in a virtual machine): your own programs that bind
to the network interface themselves, without "LAN" your connections to the local network, and UDP flows opened before
it was turned on go past the tunnel. This is a known leak of the alpha; running the account's `tailscaled` as a user of
its own is to close it.

## Install
Download the archive for your system (macOS Apple silicon `darwin-arm64`, macOS Intel `darwin-amd64`, Windows
`windows-amd64`, Linux `linux-amd64` or `linux-arm64`) and `SHA256SUMS` **from the same release page** and compare the checksum. It shows
that the file is not damaged, but not who made it. **The steps below were not tested with the alpha's packages.**

- **macOS:** unpack the archive, move `TailSocks.app` to Applications in Finder, and open it there. It only has an ad hoc
  signature and no notarization from Apple, so Gatekeeper will **block** a downloaded copy at first. Whether to open it is
  your decision. [Apple explains](https://support.apple.com/102445) what that means.
- **Windows:** unpack the whole archive into a folder that stays, and run `tailsocks-desktop.exe`. It has no signature, so
  SmartScreen may warn you or stop it. "Connect as disk" needs WinFsp: install it yourself from
  [winfsp.dev](https://winfsp.dev), TailSocks does not include it.
  [What SmartScreen is](https://learn.microsoft.com/windows/security/operating-system-security/virus-and-threat-protection/microsoft-defender-smartscreen/).
- **Linux:** unpack the whole archive into a folder that stays, and run `./tailsocks-desktop`. `./menu.sh add` puts
  TailSocks in the menu, for you only and without administrator rights. Run `add` again after moving the folder.

**Do not turn off a protection of the system for TailSocks,** and do not go around your organization's rules. If the
system does not let the program run, do not run it.

Do not start the `tailscaled` in the package yourself. TailSocks gives it the settings it needs, such as the proxy mode
and no log uploads. Without them it works differently.

## How it works
- **Accounts go on running after the window closes and after the app quits.** To stop everything, choose "Stop all
  accounts and quit" in the tray or run `tailsocks shutdown --stop-accounts`. On macOS the command is in
  `TailSocks.app/Contents/MacOS`, elsewhere in the program's folder. It must answer
  `TailSocks is off, and so are its accounts.` If TailSocks was already off, accounts may still run. Then open
  TailSocks and try again.
- **Start at login** is off by default. It also starts accounts that you have not stopped one by one.
- TailSocks changes the **system proxy** only after you confirm it. Programs that follow the system's settings then use
  it, also for normal websites. Quitting or removing TailSocks does **not** put the old settings back: first click the
  button for that on the Apps page.
- **Data,** with the keys of the devices: `~/Library/Application Support/TailSocks` on macOS, `%APPDATA%\TailSocks` on
  Windows, and `$XDG_CONFIG_HOME/TailSocks` on Linux (usually `~/.config/TailSocks`). Show it to nobody. Received files
  are normally in the downloads folder, under `TailSocks/ACCOUNT`.

## Update
The app only tells you about a new version. Alphas and betas are marked as pre-releases on GitHub. An alpha or a beta
looks for pre-releases by itself. A stable version finds them only if you turn on **Settings → Updates → Beta versions**.
1. Put the system proxy back if you turned it on, and stop all accounts as above.
2. Rename the old folder (on macOS `TailSocks.app`) and put the new version where it was. Do not mix the files of two
   versions. The data is elsewhere and stays. Going back to an older version was not tested.
3. On Linux run `./menu.sh add` again. Open the new version, and check in the settings that "Start at login" starts it. When
   everything works, you can delete the old copy.

## Remove
First, **on every system:** put the system proxy back and turn off "Start at login". If you remove TailSocks for good,
also log out of the accounts. **Then** stop them all. The device may still be listed in your network's admin panel,
where you can remove it. After that:
- **macOS:** delete `TailSocks.app`.
- **Windows:** delete the program's folder. If it is in use, accounts are still running.
- **Linux:** run `./menu.sh remove` and **then** delete the program's folder.

The data stays. To delete the keys and settings too, delete the data folder as well. This cannot be undone. Received
files are deleted separately.

## What is sent, and where
By default TailSocks sends no logs to Tailscale ([supervisor.go:687](go/internal/supervisor/supervisor.go#L687)). It has
no statistics or crash reports of its own. **So networks that require data plane audit logs do not connect:**
`tailscaled` disconnects and tells you to remove `--no-logs-no-support`, although you never set it. This alpha does not
change that, and TailSocks does not turn log uploads on.

- **The control server** (Tailscale's or your own) gets what the network needs: keys and addresses, the device's name (by
  default the computer's name with `-tailsocks`, [nodename.go:12](go/internal/account/nodename.go#L12)), the system, the
  version, a mark that it is TailSocks ([d0_desktop_app.go.txt:10](patches/d0_desktop_app.go.txt#L10)), and that log uploads are off. Other devices in
  the network also see the name, the system and addresses. The STUN and DERP servers in its settings see your IP
  address. Traffic through DERP is encrypted. `tailscaled` may ask your router to open a port.
- **If the control server's address cannot be found,** `tailscaled` may ask Tailscale's DERP servers for it, also with
  Headscale. They then see the server's name and your IP address.
- **DNS:** by default TailSocks sets no servers of its own. If you turn on the kill switch without servers of your own,
  `1.1.1.1` and `8.8.8.8` become the fallback ([options.go:12](go/internal/supervisor/options.go#L12),
  [controlproxy.go:365](go/internal/supervisor/controlproxy.go#L365)).
- **The admin console** asks `api.tailscale.com` or your own Headscale, and also in the background if you turn the
  background checks on. **TailCat and sign-in on a TV** may ask `tailcat.dev` and relays, after your yes.
- **GitHub** (`api.github.com`) is asked for new versions at launch ([update.go:30](go/internal/update/update.go#L30),
  [updates.rs:54](crates/tailsocks-app/src/general/updates.rs#L54)). You can turn that off. It sees your IP address or the
  proxy's. The question normally does not go through the exit node. So with a kill switch on, it is not sent at launch
  but only when you click.
- **Policy templates** are fetched from `bropines.github.io` only when you click "Download new templates"
  ([templates.rs:359](crates/tailsocks-app/src/screens/admin/policy/templates.rs#L359)). They are not asked for otherwise.
- **The rest stays on the computer:** the MCP server talks to its client through stdin and stdout, opens no port, and
  keeps only a hash of the token. Wake-on-LAN goes through a device of your tailnet. Admin console tokens and passwords
  are kept only in the layer's memory by default.

Websites and devices that you open through the proxies, and your exit node, see these connections as usual.

## For developers
These are in Russian: [building and tests](docs/BUILDING.md), [releases](docs/RELEASE.md), [what is done](docs/PARITY.md)
and [what was tested](docs/TEST-PHASE.md). A window with made-up accounts:
`cargo run -p tailsocks-app -- --demo`.

The licence is [BSD 3-Clause](LICENSE). The licences of other software are in the package's `licenses` folder and in the
app. TailSocks is not affiliated with Tailscale Inc. "Tailscale" is a trademark of Tailscale Inc.
