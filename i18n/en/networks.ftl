# Messages start with "networks-", and the title is "networks".

networks = Networks past the kill switch
networks-hint = With the kill switch, other VPNs such as NetBird and the local network may not be reachable through this account's proxies. Connections to the networks that you allow here go directly, around the exit node, also while it works. Nothing is allowed by itself.
networks-off-hint = If the VPN that a network belongs to is off, connections to its addresses go to the ordinary network. Someone else may have these addresses there.
networks-first-hint = The addresses of the tailnet's devices, and the subnets that this account uses, always go to the tailnet. Until the account knows them, nothing is allowed.
networks-dns-hint = A DNS server in an allowed network is also asked directly, but not over HTTPS. While an exit node is selected, it gets only public names, and names that the tailnet itself sends to it.
networks-allowed = Allowed networks
networks-none = No networks
networks-count = Past the kill switch: { $count }
networks-remove = Remove
networks-allow = Allow

networks-found = Networks of other VPNs
networks-search = Search for networks
networks-search-hint = VPNs that look like Ethernet, public networks and single addresses are not searched for. Nothing that is found is allowed by itself.
networks-found-none = No other network was found
networks-found-error = Not all were found: { $reason }
networks-not-connected = Not known: there is no connection
networks-unclear = The networks could not be read from the answer.
networks-again = Look again
networks-program = { $program }, on the interface { $interface }. The program is a guess by what runs and the interface.
networks-interface = On the interface { $interface }.

# Each warning in a few words, and as a whole
networks-tailnet-short = addresses of the tailnet
networks-tailnet = It contains addresses of the tailnet. They still go to the tailnet, not to the other network: { $what }
networks-tailnet-unknown-short = addresses of the tailnet: not known
networks-tailnet-unknown = It is not known whether it contains addresses of the tailnet.
networks-public-short = addresses on the internet
networks-public = It contains addresses on the internet. Their owners will see this computer's address instead of the exit node's.
networks-dns-short = the account's DNS servers
networks-dns = These DNS servers of the account are in it: { $servers }. If the account asks them, they and the network on the way can see the names and this computer's address.
networks-cgnat-short = All of 100.64.0.0/10 is allowed already
networks-cgnat = “Protection” already allows all of 100.64.0.0/10, except for the tailnet. Turn that off to allow only single networks.

networks-add = Another network
networks-add-hint = For example the one at home: 192.168.1.0/24
