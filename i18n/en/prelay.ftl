# Messages start with "prelay-". They are about peer relays in the access policy.
prelay-intro = Peer relays are devices that pass on traffic for devices that can't connect directly. A rule says who can use which.
prelay-device = Turn the relay on on the device itself, for example with tailscale set --relay-server-port=40000. Its UDP port must be reachable.
prelay-cut-off = If you change or remove a rule, devices that can't connect directly can become slower or lose their connection.
prelay-clients = Choose devices that stay behind a strict firewall, and not phones, laptops or everyone: each one would try the relays.
prelay-setting = Whether a device's relay is turned on is its own setting, so this doesn't say it. tailscale status on the device does.
prelay-field-src = Who can use the relays
prelay-field-dst = Relays
prelay-more = More devices that take no part: { $count }
prelay-mixed = This grant also has: { $names }
prelay-mixed-info = Change its devices under “Grants”. To change them here, give the relays their own grant.
prelay-split = Give the relays their own grant
prelay-remove = Remove only the relays
