# Messages start with "protection-".

# The proxies' password
protection-password = Proxy password
protection-password-set = Set for SOCKS5 and HTTP
protection-password-none = Not set: all users here can use the proxies
protection-password-none-old = Not set: the tailnet may reach the proxies too
protection-password-off = Without a password, other users of this computer can use both proxies of this account. Devices in the tailnet can only use those that you open to them in “Local proxies”.
protection-password-off-old = Without a password, other users of this computer can use both proxies of this account. So can devices in the tailnet that are allowed to connect to this computer, unless incoming connections are blocked.
protection-password-on = The user name and the password are for both proxies, SOCKS5 and HTTP.
protection-password-limits = Some programs cannot send a proxy password. For example, browsers based on Chromium cannot send one to SOCKS5, and the system proxy of Windows cannot send one at all.
protection-password-udp = The password protects UDP through SOCKS5 less well: SOCKS5 only checks the IP address and the port of the program. If a program has not named its port, another program on this computer may take its place before its first request. In rare cases, so may a device in another account's tailnet.
protection-password-udp-title = UDP through SOCKS5
protection-password-udp-short = Not protected from the tailnet
protection-password-udp-off = SOCKS5 is open to the tailnet, and the protection of its UDP is off. Another device in this account's tailnet may send data through the proxy without the password, or get a program's answers. The protection is in “Local proxies”.
protection-password-visible = Programs of your own user can still read the password: in the environment of the running tailscaled, and in its file in the account's folder.
protection-restarts = Each change restarts this account once if it is running, and its connections end.
protection-password-generate = Create
protection-password-regenerate = Create a new one
protection-password-own = Your own password
protection-password-enter = Enter…
protection-password-see = The current password
protection-password-show = Show
protection-password-hide = Hide
protection-password-without = Use the proxies without a password
protection-password-remove = Remove
protection-user = User name
protection-secret = Password
protection-unclear = The password could not be read from the answer.

# On the accounts page
protection-urls = The proxies need a user name and a password. These buttons copy the whole address, and it contains the password:
protection-url-socks = Copy the SOCKS5 URL with the password
protection-url-http = Copy the HTTP URL with the password
protection-url-copied = Copied with the password

# On the devices page
protection-ssh = There is no SSH command to copy: these proxies need a password. nc cannot send one, and the tailsocks program is missing.

# The kill switch
protection-kill-switch = Kill switch
protection-kill-hint = While an exit node is selected but there is no route through it, connections and name lookups through this account's proxies are refused. Otherwise they would go out directly.
protection-kill-limits = It does not protect programs that do not use these proxies. Nothing is protected after this account's tailscaled has stopped either: the proxies are closed then, and programs may connect directly if they are set up to do so.
protection-around = Allow around the exit node
protection-around-on = It may go around the exit node
protection-needs = Turn on the kill switch first
protection-kill-dns = Public names, if the exit node finds none
protection-kill-dns-hint = Public names are looked up directly, but only after every way through the exit node has failed. Then the local network, its DNS servers and the public DNS servers may see them and this computer's address. Connections stay blocked.
protection-kill-cgnat = Other networks in 100.64.0.0/10
protection-kill-cgnat-hint = For networks with the same addresses as Tailscale, for example the one of your provider. Addresses in this range that no device in the tailnet has are then connected to directly, around the exit node.
protection-kill-search = Names with search domains of this computer
protection-kill-search-hint = A name that was not found is tried again with a search domain after it, for example nas.office.company.example after nas.office. The longer name, also one of another network, can then be asked directly, around the exit node. Without this, write such names in full. Names without a dot work as before.

# Its state in a few words, and as a whole
protection-short-off = The kill switch is off
protection-short-ready = On, and an exit node is selected
protection-short-no-exit = No exit node, so nothing is protected
protection-short-blocking = Blocking: there is no route
protection-short-direct-dns = Names were asked past the exit node
protection-short-not-running = Nothing is protected: tailscaled does not run
protection-short-unknown = It is not known whether it works
protection-kill-not-running =This account's tailscaled is not running, so the kill switch protects nothing now.
protection-kill-unknown = It is not known whether the kill switch works now.
protection-kill-no-exit = The kill switch is on, but no exit node is selected, so connections may go out directly.
protection-kill-ready = The kill switch is on for the selected exit node. tailscaled does not report that it is blocking anything now.
protection-kill-blocking = The kill switch is blocking connections: there is no route through the selected exit node. Choose another exit node, or turn it off.
protection-kill-direct-dns = DNS does not work through the exit node. In the last minute, names were looked up directly, as allowed in the settings.
