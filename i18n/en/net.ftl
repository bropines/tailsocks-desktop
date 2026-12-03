# Messages start with "net-". They are about pings, the network test and DNS.

net-title = Network of an account
net-now = just now
net-ago = { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
} ago
net-ms = { $ms } ms
net-unknown = Not known
net-not-understood = The app does not understand the answer
net-stop = Stop
net-stopped = Stopped
net-again = Measure again
net-more = Not shown here: { $count }
net-cut = There is more, which is not shown.
net-tun = This is about the account in proxy mode. TUN has its own tailscaled, and this says nothing about it.

# Pings to one device
net-ping-title = Ping
net-ping = Ping now
net-ping-again = Ping again
net-ping-hint = The account's tailscaled sends 5 pings, as it does by itself to find a way. They show if the device answers, and how. Programs may use another way. “Stop” sends no more. Each ping waits up to 5 seconds. The exit nodes of Mullvad cannot answer.
net-ping-try = Ping { $n } of { $count }
net-ping-none = { $count ->
    [one] No answer to the ping
   *[other] No answer to { $count } pings
}
net-ping-some = answered: { $answered } of { $count }
net-ping-silent = No answer
net-ping-impossible = It cannot answer pings
net-ping-failed = Failed: { $reason }
net-way-direct = directly, { $addr }
net-way-relay = through the relay { $addr }
net-way-peer-relay = through a peer relay, { $addr }
net-way-unknown = the way is not known

# Pings to all exit nodes
net-all = Latency
net-all-start = Ping all
net-all-again = Ping all again
net-all-hint = Up to 50 of the exit nodes shown below are tested, 4 at the same time. The search chooses which ones. This takes place only while this page is open, and it selects none of them. Only those that are online are tested. The exit nodes of Mullvad cannot answer pings. “Suggest” compares them. A short time does not say how fast an exit node's internet is.
net-all-none = None of these can answer a ping
net-all-tested = tested: { $n } of { $count }
net-all-fastest = Fastest: { $name }, { $time }
net-all-silent = None has answered
net-all-sort = Fastest first
net-all-this = fastest
net-all-no-answer = no answer
net-all-failed = failed

# The network test
net-check = Network test
net-measure = Measure now
net-check-hint = The account's tailscaled measures its network now, as it does by itself from time to time. It asks the relay servers of its control server and the router, in the usual way: its proxy for the control server and the kill switch do not change. These questions never go through an exit node. The relays see this computer's address, as always.
net-measured = Measured: { $ago }
net-no-relays = The control server gives no relays, so nothing can be measured
net-no-report = tailscaled has reported nothing in time. Is there a network?
net-connection = Connection
net-works = Works
net-works-not = Does not work
net-udp = UDP
net-udp-blocked = Blocked: devices are only reached through relays
net-udp-hint = Direct connections to other devices need UDP.
net-ipv4 = IPv4
net-ipv6 = IPv6
net-ipv6-off = Turned off in the system
net-ip-hint = The address is this computer's public one, as the relays see it. It is not the one of an exit node.
net-nat = NAT
net-nat-easy = Easy: direct connections are usually possible
net-nat-hard = Hard: direct connections are often not possible
net-nat-hint = With a hard NAT the router uses another port for each destination. Port mapping in the router can help.
net-mapping = Port mapping
net-mapping-none = The router offers none
net-mapping-hint = With it the router lets other devices connect directly. This says what the router offers, and not that a port is open now.
net-mtu = MTU
net-mtu-fine = { $mtu }, enough for { $needed }
net-mtu-small = { $mtu } is too small, { $needed } is needed
net-mtu-hint = The largest packet of the interface that leads to the internet. If it is too small, large packets can be lost on direct connections: small requests work, but large answers never arrive. Relays are not affected. The cause may be another VPN or a virtual machine.
net-portal = Sign-in pages of networks
net-portal-off = Not looked for
net-portal-hint = Hotels and cafés often have such a page (captive portal). The search for it would ask Tailscale's servers directly, around the proxy for the control server. That is why TailSocks is built without it.
net-relays = Relays: { $count }
net-relay-home = home
net-relay-unmeasured = Not measured this time
net-relays-hint = tailscaled measures all relays only every 5 minutes.

# DNS
net-dns = DNS
net-dns-network = For programs that ask 100.100.100.100
net-dns-state = DNS of the network
net-dns-settings = DNS settings
net-dns-on = On
net-dns-none = None
net-dns-off = Not used here
net-dns-off-line = You have turned the network's DNS off
net-dns-off-hint = Only 100.100.100.100 is affected. The names that the proxies look up do not depend on it. The rest of this card is what the control server has sent.
net-dns-magic = MagicDNS
net-dns-magic-off = Off in this network
net-dns-magic-hint = tailscaled knows the names of the devices itself and asks no server for them.
net-dns-servers = DNS servers
net-dns-servers-hint = For all other names. With an exit node, that node is usually asked instead.
net-dns-with-exit = { $addr } (also with an exit node)
net-dns-search = Search domains
net-dns-records = More names from the server
net-dns-routes = Own servers for domains
net-dns-routes-hint = These servers are asked for names in this domain. With an exit node, they are usually not used.
net-dns-route-none = Only names that tailscaled knows
net-dns-proxies = The account's proxies
net-dns-proxies-row = Names outside the network
net-dns-proxies-hint = The SOCKS5 and HTTP proxies know the names of the devices and the additional names from the control server. Everything else they look up as shown here, never with this computer's DNS. A program can also look up names itself, before it uses the proxy. Then this does not apply.
net-dns-proxies-tailscaled = Tailscale DNS, as above: split DNS, the exit node's DNS or the servers above, or else { $servers }. Never this computer's DNS.
net-dns-proxies-doh = The DNS-over-HTTPS server { $server }, through the exit node if there is one. Names of the network still go to Tailscale DNS.
net-dns-proxies-system = This computer's own DNS
net-dns-proxies-exit = The exit node, or else { $servers } through it. The kill switch may allow more in its settings.
net-dns-proxies-either = The exit node, or this computer's own DNS if it serves none
net-dns-lookup = Look a name up
net-dns-name = Name
net-dns-kind = Type
net-dns-result = Result
net-dns-look-up = Look up
net-dns-lookup-hint = This asks tailscaled's resolver, like a program that asks 100.100.100.100. The same servers, backup and kill switch apply. The account's proxies look names up in another way, so they may find something else. If DNS servers outside of a protected exit node may see the name, you are asked first.
net-dns-empty = No records of this type
net-dns-found = Records: { $count }
net-dns-no-name = There is no such name
net-dns-error = The answer is an error: { $code }
net-dns-answer = Answer
net-dns-ttl = Valid for { $seconds } s
net-dns-asked = Servers for this name
net-dns-asked-hint = tailscaled does not say which of them has answered. It may know the name itself, or have asked the backup DNS.
net-dns-question = Look this name up?
net-dns-question-text = Nothing has been sent yet. The name “{ $name }” may be seen by DNS servers outside of a protected exit node:
net-dns-question-long = They and the networks on the way can see the name and this computer's address. Until you leave this page, or the account's exit node or protection changes, you are not asked again for the same reasons.
net-dns-question-yes = Look it up
net-dns-question-no = Cancel
net-dns-leaves-no_exit_node = No exit node is selected, so the DNS servers of the network or the backup may be asked directly.
net-dns-leaves-no_kill_switch = The kill switch is off, so the name may go around the exit node.
net-dns-leaves-direct_dns = The kill switch may look up public names directly if the exit node finds none. Then the backup DNS servers are asked.
net-dns-leaves-networks = The kill switch allows some networks around the exit node. A DNS server there may be asked directly.
net-dns-leaves-other = Another reason: { $reason }
