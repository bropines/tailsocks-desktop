# Messages start with "tmap-". They are about the map of the tailnet.

tmap-open = Tailnet map
tmap-open-line = Devices by connection and role
tmap-title = Tailnet map
tmap-info = This device is in the middle. The rings show how traffic goes to each device: direct, through a relay, online with a path that is not checked yet, and offline.
    The marks: a small dim dot is offline, a full grey dot is online with a path that is not checked yet, a green dot is direct, a blue dot with a ring is through a relay (hover it for the relay), and the dot with a ring in the accent colour is this device. A small square at a dot is the exit node in use, a small diamond is a subnet router.
    Whether a device is direct or through a relay is only known after traffic has gone to it. “Check paths” sends a few pings, and then the marks show what tailscaled says.
    The wider a line, the faster the traffic. The speed is an average between two answers. With dashes it is not known, for example after a new WireGuard handshake: then the bytes may have been counted anew. Such devices also stay with “With traffic now”.
    Drag the map to move it. The wheel, Ctrl and the wheel, a pinch and the buttons zoom. With the keyboard: arrows move, plus and minus zoom, 0 shows everything.
    “+N” is devices that have no room. Click it for their list, or zoom in.
    The list has the same devices, with subnet routers and their routes.

tmap-view-map = Map
tmap-view-list = List
tmap-view-routes = Routes
tmap-group-route = Route
tmap-hub-derp = DERP relay { $name }
tmap-hub-peer = Relay of another device, { $name }
tmap-hub-others = Through other relays
tmap-hub-heard = { $title }, { $count ->
    [one] { $count } device
   *[other] { $count } devices
}. Opens the list of devices by relay.
tmap-zoom-in = Zoom in
tmap-zoom-out = Zoom out
tmap-zoom-home = Show everything

tmap-online-only = Online only
tmap-owner-all = All owners
tmap-owner-mine = Mine
tmap-owner-name = Owner: { $owner }
tmap-tag-all = All tags
tmap-tag-name = Tag: { $tag }
tmap-ring-only = Only { $ring }: show all
tmap-showing = Showing { $count } of { $of } devices
tmap-group-by = Group by: { $by }
tmap-group-way = Connection
tmap-group-role = Role
tmap-group-owner = Owner
tmap-group-system = System
tmap-group-state = State
tmap-state-used = A way is chosen
tmap-search = Name, address or system
tmap-more = More filters
tmap-more-count = Filters: { $count }
tmap-more-path = Way
tmap-busy = With traffic now
tmap-speed-unknown = The speed is not known now
tmap-speed-none = No traffic
tmap-path-relay = Through DERP
tmap-path-peer = Through another device
tmap-os-other = Other or not known

tmap-ring-direct = Direct
tmap-ring-relay = Relay
tmap-ring-unknown = Online, path not checked yet
tmap-ring-offline = Offline
tmap-ring-stale = Not known
tmap-legend = { $ring }: { $count }
tmap-map-name = Tailnet map with { $count } devices, this one among them. { $summary }. The arrow keys move it, plus and minus zoom, 0 shows everything. The list has the same devices.

tmap-this = This device
tmap-node-name = { $name }, { $ring }
tmap-group-more = +{ $count }
tmap-group-name = { $count } more devices, { $ring }. Opens the list of them.

tmap-role-routers = Subnet routers
tmap-role-exits = Exit nodes
tmap-role-others = Other devices
tmap-role-router = subnet router
tmap-role-exit = exit node
tmap-routes-line = Routes: { $routes }
tmap-routes-unknown = Which devices are subnet routers is not known now, so they are not in a group of their own.

tmap-expanded = open
tmap-collapsed = closed
tmap-group-heard = { $title }, { $count } devices, { $state }

tmap-places-failed = Routes and places could not be asked for: { $reason }
tmap-retry = Try again

tmap-empty = No device matches
tmap-empty-line = The filters leave no device.
tmap-clear = Clear the filters

tmap-check = Check paths
tmap-check-stop = Stop
tmap-check-progress = Checking: { $n } of { $count }
tmap-check-done = { $n } of { $count } devices answered. The marks follow the status of tailscaled, which is read again every few seconds.
tmap-check-blocked = Paths can be checked only while this device has current information about the tailnet.
tmap-check-info = Tailscaled knows whether a device is reached directly or through a relay only after traffic has gone to it. This sends a few pings to the devices that are online, a few at a time. Then the marks show what tailscaled reports. A device that does not answer stays “not checked”: nothing is guessed.
tmap-badge-exit-used = Exit node in use
tmap-card-ips = Addresses: { $value }
tmap-card-os = System: { $value }
tmap-card-path = Way: { $value }
tmap-card-seen = Last seen: { $value }
tmap-card-role = Role: { $value }
tmap-card-ping-result = Ping: { $value }
tmap-card-copy = Copy IP
tmap-card-ping = Ping
tmap-card-open = Open device page
tmap-card-close = Close
tmap-card-empty = Click a device to see its card.
