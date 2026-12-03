# Messages start with "find-".
find-read-as = Results for “{ $query }”
find-closest = No exact match. The closest:

# What people type to find a setting: "find-" and then the message of its
# title, or of the title of its category. Other names, short forms, the problem
# it solves, typical values. It is a list with commas, and an entry can have
# several words. The words of the title need not be repeated. The lists of all
# languages are always searched.

# Without these little words, "how do I change the port" is "port".
find-little-words = how, do, does, i, to, the, a, an, can, could, you, is, are, it, my, me, of, in, on, off, at, for, and, or, with, what, where, which, why, change, set, setup, configure, enable, disable, turn, switch, make, use, find, get, want, need, please, option, options, setting, settings

find-settings-look = look, design, style, ui, visual, customize, personalization
find-home-view = dashboard, layout, tiles, phone view, classic, main screen
find-home-edit-title = main screen, home screen, hide, show, blocks, cards, tiles, layout, columns, customize, put back, restore
find-home-mac-style = macos look, apple style, native look, corners
find-home-transparency = vibrancy, blur, translucent, glass, transparent, acrylic
find-home-back = mica, acrylic, backdrop, blur, transparent window, opaque
find-home-tint = opacity, panel transparency, layer, cover, darker panels, see-through
find-home-titlebar = caption, window frame, snap layouts, minimize, maximize, close buttons, decorations, header
find-general-language = locale, english, russian, translation, change language, русский, язык
find-general-theme = dark mode, light mode, night mode, dark theme, light theme, system theme, day, night
find-general-scale = font size, text size, zoom, bigger, smaller, large text, density, display size
find-look-icon = logo, change icon, dock icon, taskbar icon, program icon

find-settings-account = profile, login, sign in, node, account settings
find-settings-name = rename the account, profile name, label
find-settings-hostname = hostname, rename, machine name, node name, device name
find-settings-logout-title = logout, sign out, reset, forget, delete node key, log in again
find-console-title = cli, command line, console, shell, tailscale status, socket, terminal command

find-settings-connection = network, connectivity
find-settings-routes = subnets, accept routes, subnet router, reach the lan behind a node, routes
find-settings-shields = shields up, firewall, inbound, privacy
find-more-watch = taildrop, file transfer, busy name, interrupted transfer, sender offline
find-networks = allowed networks, exceptions, bypass exit node, split, local network, subnet, cidr, another vpn, netbird, kill switch exception

find-offers-title = share, advertise, offer, provide to the tailnet
find-offers-exit = be an exit node, share internet, advertise exit node, computer as a vpn server, act as exit node
find-offers-routes = subnet router, share lan, expose a subnet, cidr, 192.168, advertise routes
find-offers-connector = connector, saas, domain routing
find-offers-ssh = ssh, shell, terminal, remote shell, sftp, scp, command line
find-offers-tags = tags, acl tags, tag:, advertise tags, access control
find-offers-posture = posture, compliance, serial number, organisation checks, device checks, mac address
find-offers-relay = peer relay, relay server, udp relay, relay port, port forwarding, derp alternative

find-settings-protection = security, privacy, leak protection
find-protection-kill-switch = killswitch, leak, ip leak, dns leak, real address, block traffic, exit node protection, fail closed
find-protection-kill-dns = dns fallback, direct dns, dns leak, exit node dns, dns not working, kill switch dns
find-protection-kill-cgnat = cgnat, 100.64, carrier, other network, kill switch exception
find-protection-kill-search = search domain, suffix, short names, company domain, dns leak
find-more-lan = lan, printer, nas, router, chromecast, local devices with an exit node
find-more-exit-auto = exit node offline, fallback, go direct, bypass exit node, automatic
find-protection-password = pass, proxy auth, authentication, secret, login, user, username, credentials
find-drive-guard-redirects = webdav, taildrive, redirect, location, 302, shared folders proxy
find-drive-guard-pages = webdav, taildrive, csp, content security policy, html, scripts, javascript, shared folders

find-settings-proxies = proxy, socks, socks5, http proxy, listener, 127.0.0.1, localhost, loopback, nekobox, v2ray, sing-box, proxy for apps
find-ports-title = port, socks port, http port, listen address, bind, 127.0.0.1, change port, proxy address, port is busy
find-lan-title = lan, home network, wifi, tv, phone, other devices at home, proxy for the network, listen on all interfaces, bind address
find-lan-auth-delay = password delay, brute force, rate limit, wrong password, lan proxy password
find-more-open-socks = share the proxy, socks5 for other devices, expose, remote access to the proxy
find-more-open-http = share the proxy, https proxy, http for other devices, expose, proxy for a tv
find-more-udp = udp associate, udp password
find-more-strict = strict mode, firewall, block ports, inbound, localhost services
find-more-ports = allowed ports, port exceptions, 5555
find-more-stop = fail closed, emergency stop, stop the account, exposed port

find-settings-dns = resolver, nameserver, name resolution, domain names, split dns, 100.100.100.100
find-more-dns = accept dns, tailnet names, short names, ts.net, hostnames
find-control-dns = fallback dns, 8.8.8.8, 1.1.1.1, upstream dns, doh, dns over https, secure dns, encrypted dns, google dns, cloudflare
find-control-doh = doh, dns over https, adguard, nextdns, secure dns, encrypted dns, socks5h, split dns, magicdns
find-control-rescue = dns rescue, fallback, bypass, filter, nextdns, pihole, pi-hole, adguard, dns leak, servfail, refused
find-control-dns-direct = dns privacy, direct dns, socks5 dns
find-control-no-system-proxy = winhttp, system proxy, windows proxy, ignore proxy
find-filter-title = nextdns, pihole, pi-hole, ad blocker, adblock, ads, filtering, blocklist, dns server for a filter, socks5h
find-dnsb-on = dns server, local dns, dns bridge, dns for programs, 127.0.0.1:1053, 1053, magicdns for other programs, resolve tailnet names, listen on udp and tcp
find-dnsb-account = dns bridge account, which account resolves, resolver of an account
find-dnsb-address = dns bridge address, listen address, bind address, 127.0.0.1, localhost, lan dns, expose dns
find-dnsb-port = dns port, 1053, port 53, listen port, port is busy

find-settings-bypass = censorship, blocking, blocked, anti-censorship, unblock, circumvention, bypass, firewall, restricted network, cannot connect, cannot log in, rkn, great firewall, tspu, whitelist
find-control-proxy = proxy for login, upstream proxy, proxy for tailscale, cannot log in, headscale, coordination server blocked, import a proxy link, host, port, username, password
find-setup-presets = proxy presets, proxy list, templates, favourite proxies
find-more-port = port 80, https only, tls, control connection, http blocked, firewall
find-byedpi = dpi, dpi bypass, desync, goodbyedpi, zapret, anti-dpi, sni, rkn, strategy, split, fake, disorder
find-byedpi-program = ciadpi, path to ciadpi, executable
find-cache-use = offline start, netmap cache, start without the server, cached map, control unreachable, works offline
find-cache-clear = clear cache, delete cache, reset the network map, wipe cache

find-lock-title = tka, sign a node, signing key, trusted keys, lock, node key
find-lock-state = tka, signatures, sign a node, signing key, trusted keys, locked out

find-managed-title = remote control, control from a phone, remote management, pairing
find-managed-on = remote control, control this computer from a phone, pair a phone, pairing code, port 28115
find-managed-guests = other people's phones, guests, choose exit node from a phone
find-managed-full = full access, offer this computer as an exit node from a phone, remote permissions
find-managed-end = stop remote control, disconnect all phones, unpair all, revoke all, kick out

find-settings-background = keep alive, stay connected, autorun
find-general-login = autostart, boot, startup, start on boot, launch at startup, after reboot, login item
find-general-login-hidden = minimized, hidden, start in the tray, no window, menu bar
find-general-notifications = notify, alerts, toasts, messages, do not disturb

find-hot-title = shortcut, global shortcut, key combination, keybinding, keyboard, connect with a key
find-traypop-quick = quick settings, quick toggles, tray tiles, popover, menu bar switches
find-sysi-title = integration, context menu, file manager, explorer, finder
find-sysi-links = url scheme, protocol, deep links, default app for links, registry
find-sysi-menu = context menu, right click, explorer, taildrop, show more options, registry
find-sysi-send-to = explorer, sendto, shortcut, many files, taildrop
find-sysi-finder = services, quick actions, context menu, right click, taildrop
find-sysi-linux = nautilus, nemo, caja, dolphin, thunar, scripts, context menu, right click, taildrop, desktop file

find-settings-updates = new version, release, download
find-updates-on-launch = update check, new version, github release, auto update
find-updates-betas = pre-release, test versions, beta channel, experimental
find-updates-route = proxy, route, path to GitHub, update check, socks5, http proxy, direct, system proxy, account proxy, PAC
find-tray-stop-all = shutdown, exit, turn everything off, prepare the update, quit completely
find-general-show-news = changelog, release notes, update notes, news
find-general-about = version, licences, licenses, author, source code, github

find-backup-title = backup, transfer to a new computer, migrate, copy settings
find-backup-export = backup, save settings, json, share settings, export to a file
find-enc-create = full backup, encrypt, with a password
find-enc-open = open a backup, bring accounts back
find-backup-import = restore, load settings, json, recover, new computer

find-settings-diagnostics = debug, troubleshoot, bug report, problem, not working, log, logs, journal, netcheck, report, issue
find-more-restarts = reconnect, attempts, retries, restart limit, watchdog, keeps crashing, recover
find-extra-title = flags, tailscale up, command line flags, custom flags, advanced options, extra args

find-settings-tun = vpn, vpn mode, whole computer, all apps, all traffic, system-wide, wintun, utun

find-exp-title = experiments, optional features, hidden features, feature flags, labs, sunshine
find-exp-share = show serve, show funnel, show services, show certificates
find-exp-offer = show exit node offers, show subnet offers, show ssh server, show relay server
find-exp-tailcat = cat, tunnel, show tailcat
find-exp-admin = admin console, headscale admin, show admin
find-admin-title = admin console, headscale admin, show admin
find-exp-remote = remote control of android, show managing, manage a tv
find-exp-byedpi = show byedpi
find-exp-lock = show signing
find-exp-extra = show extra arguments
find-exp-webdav = show webdav, mount taildrive
find-exp-tv = show tv sign-in, television, qr
find-exp-folders = show shared folders, share a folder
find-exp-lan = show local network access, lan
find-exp-managed = show managing from a phone, remote control of this computer
find-exp-agents = show ai agents, show mcp

find-agents-title = ai, artificial intelligence, llm, claude, codex, cursor, gemini, chatgpt, assistant
find-agents-state = mcp server, ai access, agent access, claude
find-agents-new = mcp token, api token, new agent, connect claude, agent level, permissions
find-agents-end = revoke all tokens, end ai access, block agents, turn off mcp
find-agents-snippet = mcp config, mcp json, claude desktop config, set up mcp, mcp check
find-managed-port = port 28115, close the port, remote management port, paired devices
find-exp-tun = show tun, vpn mode, show vpn, whole computer
