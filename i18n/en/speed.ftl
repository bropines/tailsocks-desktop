# Messages start with "speed-".
speed-title = Speed and history
speed-line = Traffic now, and how the connection was
speed-tab = Speed
speed-history = History

# The speed
speed-rx = Received
speed-tx = Sent
speed-about = Encrypted traffic with other devices, including exit nodes, as tailscaled counts it. WireGuard's own data is included. What goes around the tailnet, what the kill switch blocks, the search for a way to a device and the headers of UDP, IP and relays are not.
    What is sent both directly and through a relay counts twice. Sent packets count even if the system could not send them. Anything that reaches tailscaled's UDP port may count as received. It is only measured while this page is open or its tile on the home page can be seen.
speed-exact = An average over { $seconds } s. Because of when it was measured, it may be up to { $percent }% off.
speed-first = Needs two measurements
speed-tile = In { $rx }, out { $tx }
speed-tile-time = An average over { $seconds } s
speed-unavailable = This tailscaled does not count its traffic
speed-minute = The last minute
speed-graph = The last minute. Received at most: { $rx }, sent at most: { $tx }
speed-missing = Not measured: { $seconds } s
speed-top = Top: { $speed }
speed-legend = Filled: received. Line: sent. Hatched: not measured.
speed-last-gap = Last gap: { $reason }

speed-gap-missed = No measurement for too long
speed-gap-failed = A measurement failed
speed-gap-connection = There was no connection
speed-gap-layer = The background program was not connected
speed-gap-restarted = tailscaled was started again, or its state changed
speed-gap-clock = The computer slept, or its clock changed
speed-gap-inexact = The answer took too long to be exact
speed-gap-reset = tailscaled started to count anew

speed-ways = Ways in the last minute
speed-ways-about = Received and sent together, only in the time that was measured. Handshakes and other small messages of WireGuard count too. The strip shows when this way was used.
speed-way-direct = Directly
speed-way-relay = Through a relay
speed-way-peer = Through another device
speed-way-other = Another way
speed-way-unused = Not used

# The history
speed-hours = { $count } h
speed-sum = In this time
speed-connected = Connected { $percent }% of the time it was on
speed-no-breaks = no interruptions
speed-breaks = { $count ->
    [one] { $count } interruption
   *[other] { $count } interruptions
}
speed-off = It was off
speed-nothing = Nothing was watched yet
speed-since = Watched since
speed-watched = First seen { $ago }
speed-gaps = Not known
speed-unwatched = Nobody watched for { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
}
speed-history-about = The history of the last 25 hours, at most 500 changes. It is only in memory and begins anew with the background program, or if the clock goes back. Nothing is known about the time before, about sleep, or about moments without news from tailscaled. Such time does not count as an interruption.
    “Or earlier” means that it was already so when the watching began. The higher the bar, the better the connection was. Hatched time was not watched. Which way the traffic took is only measured on the “Speed” tab.
speed-changes = Changes
speed-more = More
speed-seen = or earlier
speed-exit = Exit node: { $name }
speed-exit-none = No exit node
speed-exit-gone = a device that is gone

speed-kind-connected = Connected
speed-kind-blocked = The kill switch blocked
speed-kind-trouble = Connected, with a problem
speed-kind-network = No network
speed-kind-connecting = Connecting
speed-kind-you = Needed a login or an approval
speed-kind-disconnected = Disconnected
speed-kind-stopped = Turned off
speed-kind-failed = Error
speed-kind-unknown = Nobody watched
