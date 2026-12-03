# Messages start with "sysnet-".
sysnet-title = Network of this computer
sysnet-line = Route and DNS of the system
sysnet-hint = This reads what the system says about itself. It changes nothing, sends nothing and does not need special rights. It does not say why something does not work.

sysnet-ways = New connections to the internet
sysnet-tunnel = Like a VPN: { $names }
sysnet-normal = Not like a VPN: { $names }
sysnet-mixed = Different for parts of the internet: { $names }
sysnet-none = There is no way
sysnet-unknown = Not known: { $reason }
sysnet-ways-hint = TailSocks asks the system which address it would use for two parts of the internet, and finds the network interface with that address. No packet is sent. “Like a VPN” means that the interface connects only two points. Some modems do too, and some VPNs look like a normal network. If only one part can be reached, that is also “different”. A VPN can send single programs another way. That cannot be seen here. This is not about the proxies of TailSocks.

sysnet-dns = DNS servers of the system
sysnet-no-servers = It names none
sysnet-dns-nothing = DNS servers
sysnet-dns-missing = Not everything could be read
sysnet-dns-file = From /etc/resolv.conf. If it only names systemd-resolved on this computer (127.0.0.53), you also see the servers from its own file. Those are of all networks together. Servers for single names, and what another DNS program on this computer asks, are not here.
sysnet-dns-mac = From /etc/resolv.conf. macOS writes its main servers there, but most programs do not read this file. Servers for single names and those of some VPNs are not there. Which server is used for a name is not known here.
sysnet-dns-adapters = From the network adapters that are up. Windows can ask the servers of several adapters. Rules for single names (NRPT) and DNS over HTTPS are not read.
sysnet-dns-other = This app does not know where the background program has this from. Something may be missing.
