# Messages start with "listen-".
listen-title = Ports of programs
listen-line = Looks only after a click
listen-hint = Finds the TCP ports on which programs of this computer wait for connections, also those that only listen on localhost: in proxy mode, tailscaled passes connections on to 127.0.0.1. It opens no connection to them and changes nothing. UDP is not looked for, so something can still be reachable there.
listen-reach = “Open” is what this account's settings allow. The tailnet's rules decide which devices can connect. If Serve uses the same port, they reach what it shares instead. This says nothing about the local network.
listen-look = Look
listen-found = TCP ports: { $count }
listen-no-program = program not known
listen-open = Open to the tailnet by its rules
listen-maybe = Open, unless incoming connections are blocked
listen-blocked = Incoming connections are blocked
listen-closed = Closed to the tailnet
listen-incomplete = The system does not show the ports of other users
