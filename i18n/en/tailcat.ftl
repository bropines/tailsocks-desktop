# Messages start with "tailcat-". Ports are text, so that no language writes
# them like an amount.
tailcat-title = TailCat
tailcat-about = TailCat connects two computers without an account. A client makes ports of a TailCat server available here, or goes through it with a SOCKS5 proxy. The server's address is a secret: if the server lets anyone in, whoever has its address can use it, until the server gets a new one. This traffic goes outside of every account, exit node and kill switch. The system's proxy may be used for the relay, but never for a direct connection. UDP is not supported, and TailCat does not start beside TUN.
tailcat-row = On: { $on } of { $count }
tailcat-row-none = No tunnels
tailcat-tunnels = Tunnels
tailcat-none = No tunnels yet
tailcat-none-line = Start a TailCat server on the other computer, then add its address here.
tailcat-add = Add a tunnel
tailcat-gone = This tunnel does not exist any more.
tailcat-unknown = The background program is too old for TailCat.

# The state
tailcat-state = State
tailcat-state-offline = Not known now
tailcat-state-stopped = Stopped
tailcat-state-starting = Connecting…
tailcat-state-silent = Runs, but does not say its state
tailcat-state-connected = Connected
tailcat-state-direct = Connected directly, { $ms } ms
tailcat-state-relay = Connected through the relay, { $ms } ms
tailcat-state-no-answer = No answer. The server may be off or not know this key
tailcat-state-waiting = Ended, starting again
tailcat-state-ask = Not running, waits for your answer
tailcat-state-failed = Failed
tailcat-state-other = Unknown state: { $state }
tailcat-start = Start…
tailcat-stop = Stop
tailcat-give-up = Do not start it later either
tailcat-give-up-line = It is still switched on
tailcat-stop-first = Stop it first

# One tunnel
tailcat-here = On this computer
tailcat-to = To { $to } on the server
tailcat-to-udp = UDP, to { $to } on the server
tailcat-socks = SOCKS5 proxy
tailcat-socks-info = This copies the proxy's address with its user name and password. “server.tailcat” as the host is the server itself. Other addresses need a server that is an exit node. This computer looks up their names, outside of the tunnel. UDP is not supported.
tailcat-server = Server
tailcat-address = Server address
tailcat-address-info = The address begins with “tc”. It is a secret, so it is never shown. TailSocks keeps it in a file that only you can read.
tailcat-key = This client's key
tailcat-key-info = Add this public key to the server's list of allowed clients. Then nobody else with the address can connect. Each tunnel has its own key.
tailcat-relay = Relay
tailcat-relay-forget = Forget
tailcat-change = Settings
tailcat-change-do = Change…
tailcat-remove = Remove the tunnel
tailcat-remove-do = Remove…

# The form
tailcat-form-title = Tunnel
tailcat-form-name = Name
tailcat-form-keep = Leave empty to keep the old one
tailcat-form-forwards = Ports
tailcat-form-forwards-info = “8080” makes port 8080 of the server available here as 127.0.0.1:8080. “18080:80” uses port 18080 here for its port 80. “3001:192.168.1.5:3001” needs a server that is an exit node. Separate several with commas. Every program and every user of this computer can use these ports without a password. They never change by themselves, and they are closed to the devices in your tailnets.
tailcat-form-socks = SOCKS5 port
tailcat-form-socks-info = Optional. A proxy on 127.0.0.1 that goes through the server, for TCP and UDP. TailSocks always gives it a user name and a password.
tailcat-form-udp-forwards = UDP ports
tailcat-form-udp-forwards-info = Optional. Written like the ports above, but for UDP, for example “5353:53” for DNS. A UDP port may have the number of a TCP port. Whether the server shares it cannot be seen here: if it does not, nothing comes back.
tailcat-form-port = The SOCKS5 port is a number from 1 to 65535
tailcat-form-no-name = Enter a name
tailcat-form-no-address = Enter the server's address
tailcat-form-no-ports = Enter a TCP or UDP port, or a SOCKS5 port
tailcat-form-save-title = Saving does not start it
tailcat-form-save = Save

# Questions
tailcat-ask-start = Start “{ $name }”?
tailcat-start-yes = Start
tailcat-plan-forward = { $from } on this computer will lead to { $to } on the server.
tailcat-plan-forward-udp = UDP: { $from } on this computer will lead to { $to } on the server.
tailcat-plan-users = Every program and every user of this computer can use these ports without a password.
tailcat-plan-socks = The SOCKS5 proxy { $address } will lead to the server. If that is an exit node, the proxy also reaches everything behind it. It needs a password. This computer looks up the names of sites, outside of the tunnel.
tailcat-plan-outside = This traffic goes outside of every account, exit node and kill switch.
tailcat-plan-protected = The kill switch of these accounts is on, or it is not known whether it is: { $names }. It does not protect this tunnel.
tailcat-plan-site = The relay is not known yet. TailSocks first asks https://{ $site } for it. The site sees this computer's real address. After that, the relay is known.
tailcat-plan-relay = Relay: { $relays }
tailcat-plan-sees = The relay sees this computer's real address and can carry the traffic, but cannot read it. With a direct connection, the other computer sees the real address too.
tailcat-plan-insecure = TLS does not check who this relay is, so somebody on the way can take its place. Only use it if the relay is your own.
tailcat-plan-proxy = The system's proxy { $proxy } may be used for the relay and for looking it up, but never for a direct connection.
tailcat-ask-remove = Remove this tunnel?
tailcat-ask-remove-text = Its address, keys and password are deleted from this computer. This cannot be undone.
tailcat-remove-yes = Remove it

# A server
tailcat-form-kind = This computer is
tailcat-form-client = A client
tailcat-form-server = A server
tailcat-form-targets = Ports to share
tailcat-form-targets-info = Clients reach only these TCP ports, and the UDP ports below, of 127.0.0.1 on this computer, for example “22, 8080”. The proxies and tunnels of TailSocks cannot be shared: clients would get into your networks, also through your exit node.
tailcat-form-no-targets = Enter at least one TCP or UDP port
tailcat-form-udp-targets = UDP ports to share
tailcat-form-udp-targets-info = Optional. UDP ports of 127.0.0.1 on this computer, for example “53, 51820”. The same rules as for TCP ports apply.
tailcat-form-access = Who may connect
tailcat-form-access-info = With listed keys, the address alone is not enough. An empty list means nobody, and then the server does not start.
tailcat-form-listed = Listed keys
tailcat-form-anyone = Anyone
tailcat-form-keys = Keys of the clients
tailcat-form-keys-info = The public keys begin with “nodekey:”. TailSocks shows one on the page of each client tunnel. Separate several with commas.
tailcat-for-clients = For clients
tailcat-targets = Shared ports
tailcat-udp-targets = Shared UDP ports
tailcat-who = Who may connect
tailcat-who-listed = Only clients with a listed key. Keys: { $count }
tailcat-who-anyone = Anyone with the address
tailcat-own-address = Address for clients
tailcat-own-address-info = The address is a secret, so it is never shown. Give it only to those who should connect. It stays valid until you create another one.
tailcat-no-address = No address yet
tailcat-new-address = Another address
tailcat-create = Create…
tailcat-create-yes = Create the address
tailcat-state-no-client = Running, no connection so far
tailcat-state-serving = Running, open connections: { $count }
tailcat-plan-targets = Other computers on the internet will reach these ports of this computer, and nothing else: { $targets }
tailcat-plan-udp-targets = Other computers on the internet will reach these UDP ports of this computer: { $targets }
tailcat-ask-create = Create an address?
tailcat-ask-create-site = TailSocks asks https://tailcat.dev for its relays, then each relay how long it takes to answer. All of them see this computer's real address. The fastest one becomes the relay of this server. The system's proxy may be used for part of this.
tailcat-ask-create-old = If the server already has an address, it stops working, also for clients with a listed key. Nothing is shared until you start the server.
tailcat-ask-anyone = Let anyone with the address connect?
tailcat-ask-anyone-text = Everyone who gets the address can use these ports of this computer: { $ports }. That includes people to whom somebody else passes it on. The address stays valid until you create another one.
tailcat-anyone-yes = Let anyone connect

# On the other pages
tailcat-waits = TailCat: “{ $name }” waits for your answer
tailcat-waits-text = This tunnel does not run. Something about it has changed since you allowed it: a kill switch, or its relay. Look at what a start would do now.
tailcat-waits-show = Open the tunnel
