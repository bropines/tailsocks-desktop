# Messages start with "more-".
more-search = Search the settings
more-search-none = Nothing was found
more-search-none-line = Try other words, in English or in Russian.
more-unknown = Start the account and log in
more-old-layer = The background program is too old, replace it

# With the kill switch
more-lan = The local network, if the exit node fails
more-lan-hint = While there is no way through the exit node, programs that use the proxies can reach local addresses, such as a printer, around it. Devices in your network then see these connections and this computer's address. While the exit node works, such addresses go through it. It takes effect at once, without a restart.
more-lan-needs = Without the kill switch it changes nothing
more-exit-auto = Go direct while the exit node is away
more-exit-auto-hint = If the selected exit node stays unavailable for 20 seconds, TailSocks selects none, so programs that use the proxies connect directly and show this computer's address. When the node is back, it is selected again by itself. Your own choice of an exit node, or a stop of the account, ends the waiting. Only with the kill switch off.
more-exit-auto-kill = Does not work with the kill switch on
more-exit-auto-unknown = Not known whether the kill switch is off

# The proxies
more-tailnet-title = Access from the tailnet
more-open-socks = Open SOCKS5 to the tailnet
more-open-http = Open the HTTP proxy to the tailnet
more-open-hint = Devices in this account's tailnet can then use this computer as a proxy, if the network's rules allow it. They reach the internet, the local network and the tailnet as if they were this computer, with the same rules, including the kill switch. The proxies of other accounts stay closed.
more-open-effect = While a proxy is open, it does not connect to this computer itself (localhost), not even for programs on it. A change takes effect after about a second. When you close a proxy, connections of other devices through it end.
more-open-udp = Other devices need rules of the network for UDP to random ports of this computer. It does not work while the other ports are closed (see below). After you close SOCKS5, it may refuse UDP to this computer for a minute.
more-open-no-password = Open without a password
more-open-password = With a password
more-udp = Protect SOCKS5's UDP from the tailnet
more-udp-hint = SOCKS5 asks for the password when a program connects, but not for the UDP that follows. With this, it takes UDP only from the device where the program runs. It only matters while SOCKS5 is open to the tailnet. Leave it on unless UDP does not work on another device.
more-udp-off = This protection is off
more-udp-off-hint = While SOCKS5 is open to the tailnet, another device in it may send data through the proxy without the password, or take a program's place and get its answers. For a program on another device, a program on this computer may do the same. Other accounts stay protected.
more-ports-title = Other ports of this computer
more-strict = Close the other ports to the tailnet
more-strict-hint = Normally, devices in the tailnet can connect to other programs on this computer if the network's rules allow it. With this, they only reach the open ports below and the proxies that you have opened.
more-ports = Open ports
more-ports-hint = They only matter if the other ports are closed. Enter numbers with commas, and udp: for UDP, for example: 5555, udp:1234. The ports of the proxies have settings of their own.
more-stop = Stop if closing is not confirmed
more-stop-hint = If TailSocks cannot close something to the tailnet, for example because the disk is full, it warns you and keeps trying. With this, it also stops this account after a minute, or a minute and a half at most. All its connections end, and only you can start it again. Otherwise it may stay reachable until closing works or you stop the account. What you open never stops the account.

# Others
more-dns = DNS of the tailnet (MagicDNS)
more-dns-hint = It only changes the answers of 100.100.100.100, which programs ask through the proxy. Without it, the DNS servers of the tailnet and its rules for single domains are not used. Names that the proxy looks up itself do not depend on it. It takes effect at once, without a restart.
more-port = Port 443 first
more-port-hint = Some networks drop connections to the control server on port 80. If port 443 does not work in your network, turn this off: then port 80 is tried first.
more-port-http = The server has an http:// address
more-watch-title = Receiving files
more-watch = Notice sooner that a sender is gone
more-watch-hint = If a device fails while it sends a Taildrop file, the file's name can stay busy for more than two hours. With this, it is free after 75 seconds at most. A slow device can finish, but a file can also break off if the device has no network for about a minute.
more-restarts = Restarts in a row after a failure
more-restarts-hint = So often tailscaled is started again: from 0 to 99, normally 5. 0 means no limit. After it has run for more than a minute, the count starts again. An account that you stop does not start by itself.
more-restarts-wrong = Enter a number from 0 to 99.
