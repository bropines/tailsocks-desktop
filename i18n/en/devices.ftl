# Messages start with "devices-".

# The account of both screens
devices-unknown = The accounts are not known yet.
devices-outdated = This is the last known state. It may be out of date.
devices-open-accounts = Open accounts
devices-account-stopped = The account “{ $name }” is turned off. Turn it on to see its devices.
devices-account-waiting = The account “{ $name }” does not run. It will be started again.
devices-account-failed = The account “{ $name }” could not be started.
devices-account-connecting = The account “{ $name }” is connecting…
devices-account-loading = The devices of “{ $name }” are being loaded…
devices-account-login = The account “{ $name }” is not logged in.
devices-account-approval = This device must be approved by an administrator of the tailnet of “{ $name }”.
devices-account-off = The account “{ $name }” is disconnected. Connect it to see its devices.
devices-account-other = The account “{ $name }” is not connected. Its state is { $state }.

# Both lists
devices-search = Search by name, address or system
devices-online = Online
devices-offline = Offline
devices-state-unknown = Unknown
devices-was-online = was online
devices-was-offline = was offline
devices-not-found = Nothing was found
devices-clear = Clear the search
devices-elsewhere = In other filters: { $count }
devices-show-elsewhere = Show
devices-filter = Filter
devices-more = More
devices-search-short = Search
devices-choose = Choose a device
devices-kind-all = All
devices-kind-online = Online
devices-kind-mine = Mine
devices-kind-shared = Shared
devices-kind-tagged = With tags
devices-kind-mullvad = Mullvad
devices-kind-own = Own

# Devices
devices-this = This device
devices-expired = Key expired
devices-sort-state = Online first
devices-sort-name = By name
devices-empty = No other devices can be seen
devices-copy = Copy
devices-copy-name = Name
devices-copy-full-name = Full name
devices-copy-ipv4 = IPv4 address
devices-copy-ipv6 = IPv6 address
devices-copy-ssh = SSH command
devices-ssh-nc = Connects through this account's proxy and needs nc (on Linux its OpenBSD version).
devices-ssh-windows = Only works if ssh is set up to use this account's proxy: SOCKS5 { $proxy }.

# The page of one device. A reason is the end of the sentences that use it.
devices-of-account = Account “{ $name }”
devices-send = Send file…
devices-send-not = No files can be sent to it: { $reason }
devices-use-as-exit = Use as exit node
devices-use-as-exit-not = It cannot be used as an exit node: { $reason }
devices-exit-this = Selected as the exit node
devices-open-exit-nodes = Open exit nodes
devices-reason-not-current = the background program of TailSocks does not answer
devices-reason-offline = it is offline
devices-reason-busy = the exit node of this account is already being changed
devices-reason-no-id = it has no ID

# Exit nodes. What begins with "devices-kill-" is the short line for the
# message of the settings with the same end.
devices-kill = Kill switch
devices-kill-dns = DNS
devices-kill-off = Off: traffic can bypass the exit node
devices-kill-not-running = Not running: it protects nothing now
devices-kill-unknown = Not known whether it works now
devices-kill-no-exit = On, but no exit node: traffic may be direct
devices-kill-ready = On, and does not report any blocking
devices-kill-blocking = Blocks connections: no route through the exit node
devices-kill-direct-dns = Names were just asked directly
devices-exit-now = Exit node
devices-exit-no-kill = The kill switch is off. If the exit node does not work, connections through this account's proxy can go directly.
devices-exit-last = Last known choice: { $name }
devices-exit-was = last known choice
devices-exit-proxy = In proxy mode, an exit node only applies to programs that use this account's proxy.
devices-exit-none = No exit node
devices-exit-selected = Selected: { $name }
devices-exit-selected-none = No exit node is selected
devices-exit-switching = Switching to { $name }…
devices-exit-turning-off = Turning the exit node off…
devices-exit-failed = Could not switch to { $name }: { $reason }
devices-exit-none-failed = Could not turn the exit node off: { $reason }
devices-exit-not-reported = TailSocks accepted the change, but another choice is still in effect.
devices-exit-close = Close
devices-exit-unavailable = The selected exit node is not available
devices-exit-offline = { $name } is offline.
devices-exit-not-offered = { $name } does not offer an exit node.
devices-exit-missing = This account does not see a device with the ID { $name }.
devices-exit-choose = Select another one below or turn it off.
devices-exit-empty = No device offers an exit node
devices-exit-empty-why = A device must offer it, and an administrator must allow it.
