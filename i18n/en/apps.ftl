# Messages start with "apps-".
apps-title = Apps
apps-scope = Only apps that use the proxy go through Tailscale.
apps-scope-tray = Through Tailscale: only apps that use the proxy
apps-proxies = Proxies of “{ $name }”
apps-device = Device
apps-no-device = The network has no other devices for this.
apps-connection = Connection
apps-connect-first = Connect this account first
apps-not-connected = Connect this account first. While it is not connected, its proxy does not work or connects directly, around the tailnet.
apps-copy = Copy
apps-copied = Copied

# The check
apps-check = Check
apps-check-title = Check the proxy
apps-check-website = Website of the device
apps-check-hint = TailSocks opens http://device/ through this account's proxy, as a browser would. It follows no redirects.
apps-check-running = Checking, up to 15 seconds…
apps-check-failed = The check could not be done.
apps-check-url = Checked: { $url }
apps-check-answered = It works: the device answered with the HTTP code { $status }.
apps-check-redirect = The device redirects to this address, which TailSocks has not opened:
apps-check-refused = The proxy and the network work: the device was reached but refused the connection. Most likely it has no website (port 80).
apps-check-timeout = The device did not answer in time. It may be offline, or the rules of the network or a firewall may block the connection.
apps-check-not-http = The connection worked, but the answer does not look like a website.
apps-check-unreachable = The proxy works, but could not connect to the device.
apps-check-no-proxy = This account's proxy does not work.
apps-check-other = The check ended with an unknown result: { $result }

# The browser
apps-browser-title = A browser through the proxy
apps-browser-hint = Opens a separate browser profile that uses this account's proxy. Your normal profile does not change: its bookmarks and logins are not here. Ordinary websites also go through the proxy, except addresses of this computer itself. Direct WebRTC connections are off, so some calls may not work. If an organization manages the browser, its proxy settings may win.
apps-browser-supported = This works with Google Chrome, Chromium, Microsoft Edge, Brave, Vivaldi and Firefox.
apps-browser-snap = On Linux, browsers from Snap and Flatpak do not work: they cannot use the folder of the profile.
apps-browser-password = The browser will ask for the user name and the password of the proxy. You can see them in the account's settings under “Proxy password”.
apps-browser-asks = It asks for the password of the proxy
apps-browser-finding = Looking for browsers…
apps-browser-none = No browser that this works with was found
apps-browser-open = Open
apps-browser-opening = Opening the browser
apps-browser-failed = The browser could not be opened
apps-browser-profiles = The profiles stay here even after the account is removed. While the browser is closed, you can delete this folder: { $folder }

# Settings for other programs
apps-snippets-title = Settings for other programs
apps-snippets-hint = They do not have the proxy password.
apps-ssh = SSH settings file (~/.ssh/config)
apps-ssh-note = Add this to the beginning of the file, and connect with a name or an address from the Host line, where * stands for a device's name. Other SSH connections do not change. If the proxy needs a password, the tailsocks program gets it by itself.
apps-ssh-none = Not available
apps-ssh-missing = There are no settings for SSH. The tailsocks program is missing next to the app, its path cannot be used, or the device has no name or address that can be used.
apps-curl = curl
apps-curl-password = curl asks for the proxy password by itself. You can see it in the account's settings under “Proxy password”. tailsocks is the default user name. If yours is another one, replace it.
apps-env-sh = Environment variables: sh, bash, zsh
apps-env-powershell = Environment variables: PowerShell
apps-env-cmd = Environment variables: cmd
apps-env-note = They only work in this terminal window and in programs started from it. Not all programs use them. Ordinary websites also go through the proxy. Do not start TailSocks from this window.
apps-env-password = Replace USER and PASSWORD with the user name and the password of the proxy. You can see them in the account's settings under “Proxy password”. Leave Latin letters and digits as they are, and write everything else as codes, for example @ as %40. The terminal may save a command with the password in its history.

# The system's proxy
apps-system-title = System proxy
apps-system-hint = By default, TailSocks does not change it. If you turn it on for an account, all apps that follow the system settings start to use this account's proxy. It can be on for only one account at a time.
apps-system-only-default = This only works with the default data folder. Now it is another one.
apps-system-turn-on = Turn on for “{ $name }”…
apps-system-restore = Put the old settings back
apps-system-forget = Keep what is there
apps-system-forget-hint = “Keep what is there” changes nothing in the system. But TailSocks forgets the old settings and cannot put them back any more.
apps-system-checking = Checking the system settings…
apps-system-changing = Changing the settings. The system may ask for permission.
apps-system-on = The system proxy is on for “{ $name }”: { $proxy }
apps-system-partly = The system proxy is only partly on for “{ $name }” ({ $proxy }). What TailSocks has changed can be put back.
apps-system-old = The system settings are already as they were before. Click “{ $button }” to finish.
apps-system-changed = Somebody else has changed these settings since then, so TailSocks does not touch them. Change them in the system settings, or keep what is there. Now they are:
apps-system-missing = This network is not there now, so its settings cannot be put back. If it comes back, it will have the TailSocks proxy. You can remove it then.
apps-system-off-line = System proxy: “{ $name }” is not connected
apps-system-moved-line = System proxy: “{ $name }” has another port
apps-system-off-warning = The system proxy is on for “{ $name }”, but this account is not connected. Apps may have no internet or connect directly.
apps-system-moved = TailSocks turned on the system proxy for “{ $name }” with { $old }, but this account's HTTP proxy is now at { $new }. Apps may have no internet. If another program gets the old port, it receives their connections. Click “{ $button }” on the “Apps” page. Then you can turn the system proxy on again.
apps-system-show =Open the proxy settings
apps-system-quit = The accounts were not stopped: the system proxy is still on for TailSocks. Once they stop, apps may have no internet. First put the old settings back on the “Apps” page. To stop the accounts anyway, choose “Stop all accounts and quit” again.
apps-system-question = Turn on the system proxy for “{ $name }”?
apps-system-changes = { $os ->
        [macos] In all enabled network services except VPNs, the HTTP and HTTPS proxies become { $proxy }. Automatic configuration (PAC) and proxy discovery are turned off. The exceptions and the SOCKS proxy stay as they are. Services that are added later do not change. Only an administrator can change these settings.
        [windows] In the settings of your Windows user, the proxy becomes { $proxy }. The setup script (PAC) and automatic detection are turned off. The exceptions stay as they are. VPN and dial-up connections have their own settings, which do not change.
       *[other] In the GNOME settings, the HTTP and HTTPS proxies become { $proxy }, and the mode becomes manual instead of automatic (PAC) or another one. The exceptions stay as they are. KDE apps have their own settings, which do not change.
    }
apps-system-saved = TailSocks first saves the old settings. You can put them back on this page, even after a crash. If somebody else changes them later, TailSocks does not overwrite those changes but shows them.
apps-system-effects = Ordinary websites also go through the proxy. If you need another proxy to reach the internet now, you may lose it. While the account is disconnected or stopped, apps may have no internet or connect directly. Quitting TailSocks does not put the old settings back.
apps-system-may-fail = Another VPN, or an organization that manages this computer, can replace these settings. Then the system proxy does not work. Many apps cannot send a password to the system proxy.
apps-system-has-password = This proxy has a password, and TailSocks does not give it to the system. Some apps will ask for it, others cannot connect, and the system proxy may not work.
apps-system-confirm = Turn on
apps-system-not-done = Not everything was done.
apps-problem-not-first = Another TailSocks with the same data folder is running. Only that one can change the settings.
apps-problem-already-on = The system proxy is already on. First put the old settings back.
apps-problem-already-there = The system already uses this proxy, but TailSocks did not turn it on. It has no older settings to go back to, so it changed nothing.
apps-problem-password = TailSocks changed nothing. The proxy that the system has now has a password, and TailSocks could not put it back. If you do not need that proxy, first remove its password in the system settings. { $name }
apps-problem-no-network = There is no network whose settings could be changed.
apps-problem-broken = The file with the old settings of the system proxy cannot be read, so TailSocks changes neither the file nor the settings. Check the proxy in the system settings, then move this file away and restart TailSocks.
apps-problem-not-taken = The system did not take the change, although it reported no error. An organization or another program may manage these settings.
apps-problem-failed = The settings could not be read or changed.
apps-problem-left-half = After an error TailSocks could not put all of the old settings back. They are saved, so try to put them back again.
