# Messages start with "routes-".
routes-title = Check routing
routes-line = Where traffic and DNS really go
routes-hint = This reads what the system says about its routes, DNS and proxy, by running its own read-only tools. It changes nothing, sends nothing and needs no special rights. What cannot be read is shown as not known, never as fine.
routes-copy = Copy as text
routes-copy-hint = Copies all of this as text for a report. Private data, such as public addresses and names, is hidden. Read it before you share it.
routes-copy-button = Copy

routes-verdicts = Summary
routes-verdict-hint = Made from the facts below.
routes-v-all-tun = All traffic goes through a Tailscale interface ({ $subject })
routes-v-part-tun = Only a part of the traffic goes through a Tailscale interface ({ $subject })
routes-v-tailnet-only = Only tailnet addresses go through Tailscale ({ $subject })
routes-v-proxy-only = Only apps with the proxy go through Tailscale
routes-v-other-vpn = Another VPN owns the default route ({ $subject })
routes-v-no-route = This computer has no route to the internet
routes-v-routes-unknown = Where traffic goes is not known
routes-v-dns-leak = DNS can leak to { $subject } while all traffic goes through Tailscale
routes-v-dns-tailnet = All DNS servers are reached through Tailscale
routes-v-dns-system = DNS goes to the servers of the network ({ $subject })
routes-v-dns-unknown = Where DNS goes is not known
routes-v-new = Not known: { $code }

routes-ways = Routes
routes-ways-hint = The system itself chooses the interface and the gateway for each address, with all its tables and rules. Nothing is sent to these addresses. “Tailscale” means that the interface has a Tailscale address. “Looks like another VPN” means that it connects two points, or has the name of a VPN's interface. A VPN that pretends to be Ethernet is not found.
routes-default = Default route, { $family }
routes-public = Internet, { $family }
routes-range = Tailnet addresses { $range }
routes-peer = A device of the tailnet { $address }
routes-magicdns = MagicDNS 100.100.100.100
routes-resolver = DNS server { $address }
routes-none = No route
routes-via = via { $gateway }
routes-mark-tailscale = Tailscale
routes-mark-vpn = looks like another VPN
routes-mark-scoped = only for apps that choose an interface

routes-dns = DNS
routes-dns-hint = The servers that the system asks for names, in its order. The system may ask them at the same time, and a program may use its own DNS.
routes-dns-all = Servers for all names
routes-resolver-n = Server { $n }
routes-magic = MagicDNS
routes-magic-hint = Whether 100.100.100.100 is among the servers of the system.
routes-magic-default = Used for all names
routes-magic-split = Used for some names only
routes-magic-no = Not used
routes-search = Search domains
routes-rules = DNS for single domains
routes-rules-hint = Split DNS or NRPT rules: the names of a domain go to these servers.

routes-proxy = Proxy
routes-proxy-hint = Proxies that the system or this program's environment names. Programs may use them or not. Passwords are hidden.
routes-proxy-none = No proxy is set
routes-rule = Rule of the route table
routes-rule-hint = Linux rules that choose a route table, such as those of wg-quick. The three standard ones are left out.

routes-read = Where this comes from
routes-read-title = System tools
routes-read-ok = All { $count } were read
routes-read-bad = { $count } of the sources could not be read
routes-read-hint = What could not be read makes the facts above incomplete.
