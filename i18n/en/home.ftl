# Messages start with "home-".

home-title = Home
home-navigation = Navigation
home-done = Done
home-undo = Undo
home-open = Open
home-unknown = Unknown
home-was = It was: { $name }
home-no-data = No data
home-for = { $what }: { $name }
home-see-why = Click to see why
home-shared = Shared
home-others = Other accounts:
home-others-count = Other accounts: { $count }
home-has-warnings = { $name }, with warnings
home-failed = “{ $name }” could not be changed
home-more = More actions: { $name }
home-fold = Hide the tiles of “{ $name }”
home-unfold = Show the tiles of “{ $name }”
home-login = Log in
home-copy-proxy = Copy the SOCKS5 address of “{ $name }”
home-copy-ip = Copy the address of “{ $name }”
home-choose-exit = Choose an exit node
home-open-accounts = Open accounts
home-open-settings = Open settings
home-open-diagnostics = Open diagnostics

home-sent = Waiting for the answer…
home-browser = Waiting for the login in the browser…
home-approval = An administrator of the tailnet approves it
home-reason = Reason
home-log = Log
home-wait-start = Starting takes longer than usual
home-wait-start-info = tailscaled has not said yet what it does. The log may say why. You can stop the account in the menu next to the big button.
home-wait-connect = Connecting takes longer than usual
home-wait-server = The server does not answer, trying again
home-wait-info =
    Programs that get around blocking (for example zapret), a proxy or another VPN may be in the way.
    tailscaled goes on trying by itself. The log says more.
home-wait-browser = Logged in? The answer may take minutes
home-wait-browser-info =
    If you have not logged in yet, finish it in the browser.
    If you have, wait. If the connection broke, tailscaled notices it after about 3 minutes and asks again by itself. Do not ask for a new link: a login with the old one will not work then.
    Programs that get around blocking (for example zapret), a proxy or another VPN may be in the way.

home-view = Home view
home-view-hint = Each view keeps its own tiles. Changing the view changes nothing in them.
home-view-phone = Like the phone app
home-view-accounts = By account
home-view-one = One account
home-view-all = All together
home-edit = Arrange the home page
home-edit-short = Arrange
home-edit-title = Arranging the home page
home-edit-title-hint = The order, size and choice of tiles, and the number of columns. What is hidden can be added again there, and is always in the navigation.
home-edit-hint = Drag a tile or open its menu
home-edit-how = How to arrange tiles
home-edit-keys = { $os ->
        [macos]
            Tab chooses a tile. The arrows go from tile to tile, and with Option they move the tile.
            Return changes its size, Delete hides it, and Command+Z undoes the last change.
            All of this is also in the menu of the right mouse button, or with Control+Return. Changes are saved at once.
       *[other]
            Tab chooses a tile. The arrows go from tile to tile, and with Alt they move the tile.
            Enter changes its size, Delete hides it, and Ctrl+Z undoes the last change.
            All of this is also in the menu of the right mouse button, or with Shift+F10. Changes are saved at once.
    }
home-columns = Columns, at most
home-nothing-now = Nothing to show now
home-columns-auto = Automatic
home-order-up = Move “{ $name }” up
home-order-down = Move “{ $name }” down
home-add-tile = Add a tile…
home-add-title = What to add
home-add-none = Every tile is already there.
home-reset = Reset…
home-reset-title = Reset “{ $name }”?
home-reset-text = This view gets its usual tiles, columns and order again. You can undo this until you close the window.
home-reset-yes = Reset
home-damaged = The arrangement of the home page could not be read completely
home-damaged-text = What could not be read looks as usual. The file stays as it is until you change that part or reset this view.
home-not-saved = Changes are not saved

home-menu-earlier = Move earlier
home-menu-later = Move later
home-menu-widen = Use the whole row
home-menu-narrow = Use one cell
home-menu-hide = Hide
home-menu-fixed = Cannot be hidden
home-tile-more = Actions: { $name }
home-tile-hide = Hide: { $name }
home-tile-fixed = Cannot be hidden: { $name }
home-tile-widen = Use the whole row: { $name }
home-tile-narrow = Use one cell: { $name }

home-tile-status = Connection
home-tile-exit = Exit node
home-tile-devices = Devices
home-tile-files = Files
home-tile-proxy = Proxy address
home-tile-kill = Kill switch
home-tile-send = Send a file
home-tile-check = Proxy check
home-tile-system-proxy = System proxy
home-tile-accounts = Accounts
home-tile-diagnostics = Diagnostics
home-tile-apps = Apps
home-tile-add = Add an account
home-tile-settings = Settings
home-about-status = The state of the account, its main button and its exit node
home-about-exit = The exit node for programs that use the proxy, and what protects it
home-about-devices = How many devices are online, how they are reached, and the busiest ones
home-about-files = What is being sent and received
home-about-proxy = The addresses for SOCKS5 and HTTP, each with a button that copies it
home-about-kill = Whether it is on, and whether it is blocking now
home-about-send = Opens the page for sending files
home-about-check = Opens the page where the proxy can be checked
home-about-system-proxy = Whether TailSocks changed it, and for which account
home-about-accounts = How many accounts are connected
home-about-diagnostics = Whether there are warnings, for all accounts
home-about-apps = A browser and settings for programs that use the proxy
home-about-add = Opens the form for a new account
home-about-settings = All settings, also of the home page

# They open a page.
home-tile-log = Log
home-tile-dns = DNS
home-tile-netcheck = Network test
home-tile-serve = What is reachable
home-tile-tailnet-map = Tailnet map
home-tile-drive = Shared folders
home-tile-managed = Managed devices
home-tile-lock = Tailnet Lock
home-tile-dns-settings = DNS settings
home-tile-speed = Speed
home-tile-history = Connection history
home-tile-tailcat = TailCat
home-tile-admin = Admin console
home-tile-scan = QR code
home-about-log = The warnings of tailscaled and the newest line of the log
home-about-dns = MagicDNS, who answers other names, and the split DNS
home-about-netcheck = The last network test: UDP, NAT and the nearest relay. It never starts by itself
home-about-serve = Subnets, shared services and whether something is open to the internet
home-about-tailnet-map = A small map of the devices around this one
home-about-drive = Whether this computer shares folders
home-about-managed = How many devices are managed from here. Not on the home page without any
home-about-lock = Opens the state of Tailnet Lock
home-about-dns-settings = Opens the DNS settings of the account
home-about-speed = The speed and its graph for one minute. Measures only while the tile can be seen
home-about-history = How the connection was in the last 6 hours
home-about-tailcat = How many TailCat tunnels are on
home-about-admin = Opens the admin console
home-about-scan = Opens the page that reads a QR code

# Shorter than the same "accounts-state-…".
home-state-waiting = Failed, will start again soon
home-state-failed = Does not work
home-state-no-state = Waiting for the control server
home-state-needs-approval = The device waits for approval
home-state-other-user = In use by another user
home-state-unknown = Unknown: { $state }
home-connected-blocked = Kill switch is blocking
home-exit-line = Exit node: { $name }
home-exit-line-gone = Exit node: { $name }, not available
home-exit-line-none = No exit node is selected
home-exit-none = Not selected
home-exit-direct = Websites are opened directly
home-exit-gone = { $name } is not available
home-exit-waits = Direct until { $name } is back
home-exit-waits-text = No exit node is selected, so programs that use this account's proxy connect directly. The exit node is selected again by itself when it is back.
home-exit-may-be-direct = Connections may go out directly
home-exit-kill = The kill switch is on
home-exit-no-kill = Without the kill switch
home-exit-blocked = The kill switch is blocking
home-exit-kill-unknown = Whether the kill switch works is not known
home-devices-online = { $online } of { $all } online
home-devices-others = Not counting this device
home-files-old = It is not reported
home-files-waiting = Received files wait
home-files-sending = Sending: { $count }%
home-files-sending-some = Sending
home-files-to = { $file } to { $name }
home-files-receiving = Receiving
home-files-queued = Waiting to be sent: { $count }
home-files-failed = Not sent: { $count }
home-files-none = No transfers
home-files-last = Last received: { $name }
# With a no-break space, so that the port stays on the row of "HTTP".
home-proxy-ports = SOCKS5, HTTP:{ " " }{ $name }
home-proxy-no-tailnet = Not connected to the tailnet
home-proxy-off = The proxy is off
home-proxy-unknown = Whether it works is not known
home-kill-on = On
home-kill-off = Off
home-kill-off-hint = Connections may go out directly
home-kill-off-info = Without a route through the exit node, connections may go out directly.
home-kill-blocking = Blocking
home-kill-why = No route
home-kill-no-route = There is no route through the exit node
home-kill-no-exit = No exit node
home-kill-direct = Connections may go out directly
home-kill-dns = Names were looked up directly
home-kill-ready = No blocking was reported
home-kill-not-running = No protection: tailscaled is off
home-kill-unknown = Whether it works now is not known
home-send-choose = Choose files
home-send-drop = Or drop them on the window
home-send-not-now = Not possible now
home-check-hint = It never starts by itself
home-apps = Set up programs
home-apps-hint = Browser, SSH and others
home-add = Add
home-add-hint = Tailscale or your own server
home-settings-hint = TailSocks and accounts
home-accounts = { $connected } of { $all } connected
home-accounts-none = None yet
home-diagnostics-look = Something to check
home-diagnostics-none = No problems reported
home-diagnostics-running = Of the running accounts
home-diagnostics-no-account = No account is running
home-system-off = TailSocks does not change it
home-system-on = TailSocks turned it on for “{ $name }”
home-system-look = Check it in “Apps”
home-system-not-here = Not possible here
home-system-folder = Only with the default data folder
home-system-unreadable = The record cannot be read
home-system-account-unknown = The account's state is not known
home-system-not-connected = The account is not connected
home-system-no-account = The account was removed
home-system-moved = The account has another port now

home-alert-more = { $count } more
home-alert-show = { $what }. Show the details
home-alert-hide = { $what }. Hide the details
home-warn-problem = There is a problem
home-warn-blocked = There is no route through { $name }
home-warn-blocked-text = The kill switch refuses the connections and name lookups through this account's proxies that would go out directly. It does not protect programs that do not use these proxies.
home-warn-blocked-advice = If you see this while connecting, wait a little. If it stays, choose another exit node or turn it off. Without an exit node, websites will see this device's address.
home-warn-gone-open = The kill switch is off, so programs that use this account's proxies may connect directly.
home-warn-gone-kill = The kill switch is on. It does not protect programs that do not use this account's proxies.
home-warn-no-exit = The kill switch is on, but no exit node is selected
home-warn-stop-not-saved = The stop could not be saved
home-warn-more = { $count ->
        [one] And { $count } more warning
       *[other] And { $count } more warnings
    }
home-reach-may-be-open = Devices in its tailnet may still reach something that is shown as closed in the settings. A stopped account has no open proxies.
home-reach-not-applied = What you opened to the tailnet is not open yet. Nothing that is shown as closed can be reached.
home-reach-all-closed = Devices in its tailnet now reach nothing on this computer, also not what is shown as open in the settings.

home-mac-style = macOS style
home-mac-style-hint = Colours, corners and the sidebar. The setting only changes something on macOS.
home-mac-style-auto = As in this version of macOS
home-mac-style-previous = Previous, before macOS 26
home-mac-style-new = New, since macOS 26
home-transparency = See-through sidebar
home-transparency-hint = Only as far as the system allows it. TailSocks does not use the new Liquid Glass of macOS.
home-transparency-system = As in the system
home-transparency-less = Less
home-transparency-off = Off
home-back = Window background
home-back-hint = “Automatic” is Mica if this version of Windows officially supports it. Otherwise the window is opaque. Windows usually shows Mica, Mica Alt and Acrylic only while the window is active. “Solid” is never see-through. With “Leave to the system” TailSocks puts no background of its own behind the window, so that a tool such as the Windhawk mod “Translucent Windows” can show its own. Without such a tool the window shows what is behind it.
home-back-auto = Automatic
home-back-mica = Mica
home-back-mica-alt = Mica Alt
home-back-acrylic = Acrylic
home-back-blur = Blur
home-back-undocumented = { $name } (not officially supported)
home-back-slow = { $name } (not officially supported, moving the window may be slow)
home-back-solid = Solid
home-back-system = Leave to the system (Translucent Windows)
home-back-restart = The window becomes see-through after TailSocks is restarted.
home-tint = Panel tint
home-tint-hint = How much the navigation and the pages cover the window background. “Standard” is as in Windows 11.
home-tint-none = None
home-tint-light = Light
home-tint-standard = Standard
home-tint-opaque = Only for a see-through window.
home-titlebar = Title bar
home-titlebar-hint = “Windows 11” is drawn by TailSocks, with Snap layouts on the maximize button. “System” is the usual title bar of Windows. If the window cannot be moved or closed, start TailSocks with --system-frame.
home-titlebar-fluent = Windows 11
home-titlebar-system = System
home-titlebar-restart = It changes after TailSocks is restarted.
home-opaque-choose = The window is opaque, because there is no background to choose automatically in this version of Windows. You can choose one below.
home-opaque-system =The window is opaque now, because the system's settings for transparency or contrast want it so.
home-opaque-no-material = The window is opaque, because this version of the system has no suitable background for it.
home-opaque-unknown = The window is opaque, because TailSocks cannot read the system's settings for transparency and contrast.
home-opaque-failed = The window is opaque, because the system could not give it a see-through background:

# What the tiles say beyond their two lines.
home-info-direct-count = { $count } direct
home-info-relayed-count = { $count } via { $count ->
    [one] a relay
   *[other] relays
}
home-info-direct = direct
home-info-relay = relay { $where }
home-info-peer-relay = peer relay
home-info-offline = Offline
home-info-not-measured = Not measured yet
home-info-measure-hint = The button measures once
home-info-measure = Measure
home-info-measure-of = Measure the network of “{ $name }”
home-info-measure-failed = The test failed
home-info-udp = UDP works
home-info-udp-blocked = UDP is blocked
home-info-udp-unknown = UDP: not known
home-info-nat-hard = Hard NAT
home-info-nat-easy = Easy NAT
home-info-dns-off = Tailnet DNS is off
home-info-dns-off-hint = The system answers all names
home-info-dns-tailscaled = Proxies: Tailscale DNS
home-info-dns-doh = Proxies: your DNS-over-HTTPS
home-info-magic-on = MagicDNS on
home-info-magic-off = MagicDNS off
home-info-dns-system = Other names: the system
home-info-dns-exit = Through the exit node
home-info-dns-exit-or-system = The exit node, or the system
home-info-dns-servers = { $name } and { $count } more
home-info-dns-split = Split DNS: { $count ->
    [one] { $count } domain
   *[other] { $count } domains
}
home-info-funnel-on = Open to the internet
home-info-shared-none = Nothing shared
home-info-shared = { $count } shared
home-info-routes = { $count ->
    [one] { $count } subnet
   *[other] { $count } subnets
}
home-info-routes-unknown = Subnets: not known
home-info-funnel-ports = Funnel ports: { $name }
home-info-no-warnings = No warnings
home-info-warnings = { $count ->
    [one] { $count } warning
   *[other] { $count } warnings
}
home-info-and-more = { $name }, and { $count } more
home-info-change-exit = Change
home-info-change-exit-of = Change the exit node of “{ $name }”
home-info-exit-none = No exit node
home-info-exit-offline = { $name } (offline)
home-info-exit-all = All exit nodes…
home-info-sharing = { $count ->
    [one] Shares { $count } folder
   *[other] Shares { $count } folders
}
home-info-sharing-problem = Sharing does not work
home-info-sharing-off = Shares no folders
home-info-downloads = { $count ->
    [one] { $count } download
   *[other] { $count } downloads
}
home-info-asking = Asking…
home-info-http = HTTP { $name }
home-info-copy = Copy { $name }
home-info-active = Active devices
home-info-active-none = No traffic to other devices right now
home-info-mode = Mode
home-info-mode-proxy = Proxy
home-info-mode-hev = TUN via hev
home-info-mode-native = TUN native
home-mode-unknown = The state of TUN is not known now, so no mode is shown as chosen.
home-mode-no-owner = TUN has no owner yet: an administrator chooses the first one.
home-mode-other-user = TUN belongs to another user of this computer.
home-mode-changing = TUN is being turned on or off, or it is not certain that its block is gone. See the TUN page.
home-mode-held = TUN via hev is on for { $name }. Only one account can hold TUN.
home-mode-one = Only one mode of TUN can be on: turn the current one off first.
home-mode-native-own = Native TUN has its own node and is the same for every account.
