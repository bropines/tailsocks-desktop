# Messages start with "offers-".
offers-title = For other devices
offers-title-line = Exit node, subnets, tags
offers-approval-hint = The administrator of the network also has to approve this on the control server, unless its rules do that. Until then nobody can use it.
offers-approval-unknown = It is not known if it is approved
offers-waiting = Waits for the administrator
offers-approved = Approved by the server
offers-tun-hint = TUN has its own settings, and this does not change them. While TUN is on, the connections of these devices take its way, like those of other programs on this computer.
offers-shields = Incoming connections are blocked
offers-shields-line = What you offer cannot be used now
offers-shields-hint = Nobody can use the exit node, the subnets, the app connector or SSH until you allow incoming connections again, in the settings under “Connection”. The relay does not depend on this.

# The internet and networks
offers-traffic = Internet and networks
offers-exit = Offer the internet
offers-exit-hint = This computer becomes an exit node. Devices can choose it and then use the internet through it, if the network's rules allow it.
offers-exit-used = An exit node is selected here
offers-routes = Offered subnets
offers-routes-hint = Networks that other devices can reach through this computer, for example 192.168.1.0/24, 10.0.0.0/8. Put commas between them. An empty field offers none.
offers-routes-self-hint = If this computer has an address in such a network, devices can also reach its programs at that address, even if the other ports are closed to the tailnet.
offers-routes-waiting = Not approved yet: { $networks }
offers-connector = App connector
offers-connector-hint = Devices reach certain websites and services through this computer. The administrator chooses the domains in the network's rules. tailscaled adds their addresses by itself. Headscale may not support this.
offers-connector-off-hint = When you turn it off, all single addresses that this computer offers are withdrawn, including those you have entered. Other subnets stay.
offers-connector-mac = Tailscale does not officially support this on macOS. It may be slow or unreliable.
offers-connector-learned = Single addresses: { $count }

# This computer
offers-access = This computer
offers-ssh = Tailscale SSH server
offers-ssh-hint = People can log in to this computer and use its command line, without a password or an SSH key. The SSH rules of the network say who can. They can only log in as the user who runs TailSocks.
offers-ssh-port-hint = It takes port 22 of this computer's addresses in the tailnet, so another SSH server cannot be reached there. Closing the other ports to the tailnet does not close it. Blocking incoming connections does.
offers-ssh-refused-hint = If the network stops allowing SSH, tailscaled changes no settings of this account until you turn the server off, not even the exit node. You can always stop the account.
offers-ssh-on = Others can log in as { $user }
offers-ssh-refused = The network does not allow it, turn it off
offers-user-unknown = the user who runs TailSocks
offers-tags = Tags of this device
offers-tags-hint = The network's rules can use tags to say what a device can do. A device with tags belongs to nobody. Put commas between them, for example: server, tag:home. The administrator has to allow your user these tags.
offers-tags-login-hint = If the rules do not allow a change, Tailscale's server ends the login, and you have to log in again. It also does this if you remove all tags. Headscale may only use new tags at the next login.
offers-tags-same = The device has these tags
offers-tags-none = The server has not given them yet
offers-tags-now = The device now has: { $tags }
offers-posture = Report data about this computer
offers-posture-hint = The control server can ask for this computer's serial numbers and the MAC addresses of its network adapters. The administrator can use them in the network's rules. Tailscale needs this setting for device checks, and Headscale may not support it.

# The relay
offers-relay-title = Connections between other devices
offers-relay = Relay for other devices
offers-relay-hint = If two devices cannot connect directly, they can send their data through this computer. It is encrypted, so this computer cannot read it. This opens a UDP port in all networks of this computer. Your firewall or router may still block it.
offers-relay-rules-hint = The network's rules must allow devices to use this relay. Headscale may not support it.
offers-relay-refused = The control server does not allow it
offers-relay-addresses = Also at { $addresses }
offers-relay-port = UDP port of the relay
offers-relay-port-hint = From 0 to 65535. With 0 it is any free port, a new one each time. An empty field turns the relay off.

# The questions
offers-ask-account = Account: { $name }
offers-ask-offer = Offer
offers-ask-on = Turn on
offers-ask-change = Change
offers-ask-direct = Their connections leave directly from this computer and use its address. They go past an exit node that you select here, and past its kill switch. Your own connections do not change.
offers-ask-exit = Offer the internet through this computer?
offers-ask-exit-text = After the approval, devices in this account's tailnet can use the internet through this computer, if the network's rules allow it. Websites will see this computer's address. Its local networks are only reachable if you also offer them as subnets.
offers-ask-routes = Offer these subnets?
offers-ask-routes-text = New: { $value }. After the approval, devices in this account's tailnet can reach everything there through this computer, if the network's rules allow it. If this computer has an address there, this includes its own programs, even if the other ports are closed to the tailnet.
offers-ask-connector = Turn on the app connector?
offers-ask-connector-text = Devices in this account's tailnet can reach the domains that the administrator chooses through this computer, if the network's rules allow it. tailscaled offers their addresses by itself, and the administrator can change the domains at any time. Those services will see this computer's address. When you turn the connector off, all single addresses are withdrawn, including those you have entered.
offers-ask-ssh = Let others log in over SSH?
offers-ask-ssh-text = Anyone whom the SSH rules of this account's tailnet allow can log in as { $value }, without a password or a key. They can do what this user can: read and change its files, including TailSocks keys and passwords, run programs, and use its networks. The administrator can change these rules at any time. While incoming connections are blocked, nobody can log in. The server takes port 22 in the tailnet, even if the other ports are closed.
offers-ask-tags = Change the tags?
offers-ask-tags-text = Tags: { $value }. A device with tags belongs to nobody, so other rules apply to it: for example, who can connect to it and what it can reach. If the rules do not allow the change, the server may end the login. Then connections through the tailnet stop until you log in again. Programs may then connect directly, unless an exit node with the kill switch protects them.
offers-ask-no-tags-text = All tags will be removed. Tailscale's server then ends the login, and connections through the tailnet stop until you log in again. Programs may then connect directly, unless an exit node with the kill switch protects them.
offers-ask-posture = Report data about this computer?
offers-ask-posture-text = This account's control server can then ask for this computer's serial numbers and the MAC addresses of its network adapters. They stay the same and identify this computer. You can turn this off, but the server may keep what it has.
offers-ask-relay = Turn on the relay?
offers-ask-relay-text = UDP port { $value } opens in all networks of this computer, including the internet if it can be reached from there. With 0 it is any free port. Devices that the rules of this account's tailnet allow can send encrypted data to each other through it, which uses your connection. They learn this computer's addresses. To find them, tailscaled asks the relay servers of the network directly, past an exit node.
