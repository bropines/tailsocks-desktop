# Changelog

What changes in TailSocks Desktop, in the format of [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). The app
shows it under "What's new", in Russian from `CHANGELOG_RU.md`, which has the same versions, groups and number of
lines. Plain text only: no bold, links or code. The versions are not those of the Android app. A release also names the
Android version that its patches come from.

## [0.1.0-alpha.2] - 2026-12-04

Every package now includes hev (TUN via hev) and ByeDPI. On Windows and Linux they were built but never run, so they are not checked there. GitHub only builds the packages.

### Added

- hev-socks5-tunnel and ByeDPI in all five packages, including Windows and Linux.

### Changed

- The user's stop is final: a layer that was still starting or waiting for a lock no longer comes back after the user stopped it. The app now also tells the layer when it started it (--spawned), as the command line program does.
- Windows: a second start no longer delivers the same thing twice.
- The patches of Tailscale that are shared with Android are still those based on its version 6.6.4.

## [0.1.0-alpha.1] - 2026-12-03

This is the first public alpha of the proxy mode. Something may not work, and the look is temporary. TUN, which would send the traffic of the whole computer, is hidden and off, and not tested enough to rely on.
Tested on macOS with a real Headscale server: login with a key, traffic, files, exit nodes, the kill switch, failures and logout. On Windows 11 only the automatic tests ran, and pictures of the demo were checked: no real accounts, tray icon or notifications. On Linux the app only ran as a demo, on Fedora and Ubuntu, without accounts. The proxy mode was also tested for leaks on Linux in a virtual machine, with an earlier build.
The packages of this alpha have not been tested with a real account on any system yet.

### Added

- Several accounts at the same time, each with its own SOCKS5 and HTTP proxy. No administrator rights are needed. Headscale and other control servers work too.
- Login with a link or an auth key, logout, and the name of this computer in the network.
- Accounts keep running after the window closes and after TailSocks quits. After a crash they start again.
- A list of devices: how the traffic goes, owners, tags, key expiry and commands to copy. SSH goes through the account's proxy and works with its password.
- Exit nodes, also in the tray menu, and a suggestion for the best one.
- Taildrop: receive and send files, also by dropping them on the window. Each account has its own folder, and files are marked as downloaded if the system can do that.
- A password for the SOCKS5 and HTTP proxies, off by default.
- A kill switch for the exit node, off by default: while there is no route through the selected exit node, connections and names through the account's proxies are refused.
- A proxy for the control server: your own, the system's or none, for each account. DNS settings. If the control server cannot be reached, the reason is shown.
- Names given to the SOCKS5 and HTTP proxies are looked up by Tailscale's own DNS, with MagicDNS, split DNS and the exit node's DNS, never by this computer's DNS. An account can use its own DNS-over-HTTPS server for other names instead, such as AdGuard's.
- Diagnostics: warnings, logs and a check of the setup. Private data is hidden as well as possible when a report is copied.
- Apps: check an account's proxy, open a browser through it, copy ready commands, or turn on the system proxy and put the old settings back.
- The kill switch can allow single networks, for example of another VPN. The list is empty by default.
- A check for new versions on GitHub, with stable and pre-release channels (Settings, Updates, Beta versions). Until you choose, an alpha or a beta also looks for pre-releases, and a stable version does not. It only tells you: it downloads and installs nothing.
- A notification when the kill switch blocks connections, off by default like the others.
- A tray icon with a menu, if your system can show one.
- The command line program tailsocks, also tailsocks --version.
- Language (Russian, English, Japanese, Korean, simplified and traditional Chinese) and theme of the app, also without a restart.
- Start at login, off by default. TailSocks can start with only its tray icon.
- Notifications, off by default: an account needs a new login, its key expires soon or has expired, it has stopped working, the selected exit node is unavailable or back, or files have arrived. They never show email addresses or names of networks and devices.
- About TailSocks, with the licences of other software, and this list.
- Experimental features, all off by default: they are turned on in Settings, under Experimental. Most were not tested with real networks.
- An MCP server for AI agents (tailsocks mcp). It works only with a token, which is shown once and stored as a hash. Four levels: read, ask about every change, ask about dangerous ones, and full access. It opens no port.
- The admin console of Tailscale and Headscale: devices, users, keys, a policy editor with a visual view and 20 templates, and new templates on request. A token can optionally be kept in the system store (Keychain, Credential Manager or Secret Service). It is off by default.
- Managing phones and TVs, and, after pairing, this computer. Signing in a TV with a QR code.
- TailCat: tunnels without an account, with TCP and UDP ports, several servers and the address as a QR code.
- Serve, Funnel and Tailscale Services, Taildrive with WebDAV, offering an exit node and subnets, Tailnet Lock and SSH.
- Wake-on-LAN through a device of your tailnet.
- Trusted networks, where the proxies pause by themselves, and a PAC file for the browser.
- Confirming changes to protection with Touch ID, Windows Hello or the system password, off by default.
- Proxies in the local network with a password, network maps, pings, the network test and DNS, encrypted copies of the settings without node keys, and tailsocks:// links (not on Windows).
- ByeDPI for the control server, in the packages for macOS.
- On Windows, a title bar like that of Windows 11 with Snap layouts, a solid window background or one left to the system for tools such as Translucent Windows, and a choice of how much the panels cover it.
- Check routing, under Diagnostics and as the command tailsocks routes: where this computer really sends the internet, the tailnet and DNS, with the DNS servers and rules, the system proxy and a verdict for each. It only reads, and what it cannot read is shown as not known. It is also in the report.

### Changed

- Tailscale with our patches. Those shared with Android are based on its version 6.6.4 and have newer changes that are not in an Android release yet.
- Fixes and hardening in the core and in the layer.
- The look of the app is temporary and will be redesigned later.
- The sidebar has Serve / Funnel and Logs as pages of their own, and the page of the files has buttons for the settings of Taildrop and Taildrive.
- On macOS and Windows the title bar is one with the window: the sidebar reaches the top edge, and the page title shares the row of the window buttons on macOS.

### Security

- By default, the proxies of all accounts are closed to the devices in your tailnets.
- The system proxy is changed only after you confirm, and it is put back only with the button.
- Auth keys are never stored, logged, shown or passed as a program's argument. The token of an AI agent is shown once and is not accepted as an argument.
- Experimental features that can give others access to the computer are marked as such, are off by default and ask before they act.
- Known leak of TUN via hev on macOS, which is hidden and tested only in a virtual machine: your own programs that bind to the network interface themselves, without LAN your connections to the local network, and UDP flows opened before it was turned on go past the tunnel.
