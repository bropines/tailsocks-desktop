# Messages start with "tun-". Every one of them gets $os: linux, macos or
# windows. On macOS the block is only partial, so only Linux may say "kill
# switch". Nothing here may promise what the limits deny: TUN is not tested.

tun-title = TUN
tun-preview = TUN is experimental. It was tested only in virtual machines, so do not rely on it. It changes the network of the whole computer, for all of its users.

# The state in a few words. "Not known" never means "off".
tun-now-absent = The TUN service does not run
tun-now-no-layer = Not known: no connection to TailSocks
tun-now-unknown = Not known
tun-now-blocking = No internet: the block is on, and TUN does not work
tun-now-lost = The exit node was lost, and the block stays
tun-now-stopped = Off
tun-now-starting = Starting
tun-now-waiting = Stopped, will start again
tun-now-failed = Does not work
tun-now-conflict = Cannot start now
tun-now-running = Running, the connection is not known
tun-now-connected = Connected
tun-now-disconnected = Disconnected
tun-now-connecting = Connecting
tun-now-login = Login needed
tun-now-approval = An admin of the network must approve this device

# One line each. The whole text opens below it.
tun-line-preview = Experimental: tested only in virtual machines
tun-line-blocking = The block is on, so there is no internet
tun-line-direct = There is no block, also while TUN works
tun-line-other-program = Another program has ended the block
tun-line-unknown = It is not known whether the block is on
tun-line-browser = The block is on: no browser here can open the login page
tun-browser-text = Open the link on another device, with the QR code or a copy of the link, or log in with an auth key. This adds this computer, not the other device.
tun-line-owner-other = TUN belongs to another user
tun-line-owner-none = TUN has no owner yet
tun-line-owner-unknown = It is not known who owns TUN
tun-line-service = The state of TUN is not known
tun-line-node = Something could not be read
tun-lost = The exit node was lost. Choose one again
tun-lost-text = tailscaled does not know the selected exit node any more. While TUN is on, the block stays until you choose an exit node. To go on without one, turn TUN off and then on again. When TUN is off, programs can connect directly.
tun-lost-choose = Choose an exit node

# Its own account
tun-account-title = Account
tun-node-later = Not known. It is shown while TUN runs and you are its owner.
tun-value-unknown = Not known
tun-wait = Not possible now
tun-only-owner = Only the owner can change this, while the state is known
tun-choose-server = Choose a server. Your own one needs its full address.
tun-login-key = Log in with the key
tun-user = User
tun-tailnet = Network
tun-device = This device
tun-key = Key expires
tun-key-never = Never
tun-key-expired = It has expired
tun-key-days = { $days ->
        [0] Today
        [one] In { $days } day
       *[other] In { $days } days
    }
tun-connection = Connection
tun-login-row = Login
tun-disconnect = Disconnect
tun-logout = Log out
tun-new-link = Get a new link for TUN?
tun-new-link-server = The new link is for this server: { $server }
tun-unconfirmed = Logged out here. The control server did not confirm it and may still list this device

# Its exit node
tun-exit-title = Exit node
tun-exit-now = Now
tun-exit-choose = Choose
tun-exit-without = Without an exit node
tun-exit-remove = Remove
tun-exit-lan = Local network beside the exit node
tun-exit-login = Log in and connect first. tailscaled does not save a choice from before the login.
tun-exit-none = None
tun-exit-automatic = Chosen automatically, not known which one
tun-exit-online = { $name }, online
tun-exit-offline = { $name }, offline
tun-exit-gone = { $name } is not an exit node of this network any more
tun-exit-unsure = { $name }, not known whether it is online
tun-exit-unknown = Not known
tun-exit-search = Search by name
tun-exit-nothing = This network has no exit nodes.
tun-exit-not-found = No exit node has this name.
tun-exit-suggested = suggested

# What is known now
tun-asking = Asking the TUN service…
tun-no-layer = The background program of TailSocks does not answer, so the state of TUN is not known. That does not mean that TUN or its block is off.
tun-absent = The TUN service is not installed or does not run. If it has set up a block before, that may still be there. The administrator's commands below can end it.
tun-unknown = It is not known what the TUN service does. That does not mean that TUN or its block is off.
tun-says = The service or the background program says:
tun-state-stopped = TUN is stopped
tun-state-starting = TUN is starting
tun-state-running = The process of TUN runs. Whether its network works is not known here
tun-state-waiting = TUN ended, and the service will start it again
tun-state-failed = TUN does not work: the service has given up, or it does not know what runs
tun-state-conflict = TUN cannot be started now: another Tailscale client may be running. When the reason is gone, turn TUN on again
tun-state-other = A state that this version does not know: { $state }
tun-wanted-on = Its owner has turned TUN on.
tun-wanted-off = Its owner has turned TUN off.
tun-owner-you = You are the owner of TUN ({ $owner }).
tun-owner-other = The owner of TUN is another user ({ $owner }). Only the owner can control it.
tun-owner-none = TUN has no owner. An administrator must choose one with a command below.
tun-owner-unknown = The owner of TUN is { $owner }. Whether that is you is not known.
tun-ssh-on = An administrator has allowed Tailscale SSH in TUN.
tun-ssh-off = Tailscale SSH in TUN is off.

# The block now
tun-block-blocking = The block is on and TUN does not work, so there is no internet. It comes back when TUN works, or when you allow direct access. A browser cannot open a login page either.
tun-block-on = The block is on. Its limits are listed below. If TUN asks for a login, a browser cannot open its page.
tun-block-lan = The block lets the local network through, but not its DNS.
tun-block-off = There is no block now. This does not mean that direct access works.
tun-block-no-exit = There is no block now. The service only sets it up if an exit node is selected or if that is not known. This does not mean that direct access works.
tun-block-direct = There is no block, also while TUN works, because direct access was chosen. This does not mean that direct access works.
tun-block-unknown = It is not known whether the block is on ({ $block }). Assume neither that it protects you nor that it is off.
tun-block-other-program = Another program has removed the block or has put its own rules first, and the service cannot undo that. Traffic may go directly, around the exit node. Assume neither that the block protects you nor that it is off.

# Turning it on and off
tun-on = Turn TUN on
tun-on-again = Try again
tun-off = Turn TUN off and end the block
tun-allow = Allow direct access
tun-off-hint = TUN is turned off, and its block ends with it. The setting for the block stays for the next time. This button also works while the state is not known. If it does not help, the owner can run tailsocks-service off, and an administrator the commands below.
tun-changing = Waiting for the service. Turning TUN off can take more than a minute.
tun-error-tun_absent = Nothing was changed: the TUN service is not installed or does not run. A block may still be there
tun-error-tun_no_connection = Nothing was changed: the TUN service could not be reached. A block may still be there
tun-error-tun_unclear = It is not known whether the TUN service did this. Look at its state
tun-error-tun_not_allowed = The TUN service does not allow this
tun-error-tun_busy = The TUN service has too many requests. Try again in some seconds
tun-error-tun_failed = The TUN service reported an error
tun-error-tun_bad_request = The TUN service did not accept the request
tun-error-tun_protocol_mismatch = The TUN service has another version. Update it and TailSocks
tun-error-tun_not_owner = Only the owner of TUN can do this
tun-error-tun_not_running = Nothing was changed: TUN does not run

# The settings
tun-protection-title = Protection
tun-protection = { $os ->
        [linux] Kill switch (not tested)
        [macos] Partial protection (not tested)
       *[other] Block (not tested)
    }
tun-protection-hint = { $os ->
        [linux] If an exit node is selected, or if that is not known, the service sets up a block. It should let out only the tunnel and what the limits name. Off by default.
        [macos] If an exit node is selected, or if that is not known, the service adds pf rules. They protect only in part: they are not there when the computer starts, and another program can end them. Read the limits below. Off by default.
       *[other] If an exit node is selected, or if that is not known, the service sets up a block. It should let out only the tunnel and what the limits name. Off by default.
    }
tun-failure = If TUN does not work
tun-failure-block = Block. There is no internet until TUN works or you allow direct access
tun-failure-direct = Allow direct access. There are no rules of the block, also while TUN works
tun-failure-other = A choice that this version does not know: { $value }
tun-routes = Let tailscaled connect directly while a route is missing
tun-routes-hint = Off is safer. It is about tailscaled's own connections that belong in the tunnel, such as DNS over HTTPS. Until the system has been given their route, they are refused. With this setting they go out directly, around the exit node.
tun-lookup = Ask the current network's DNS for your control server as a last resort
tun-lookup-hint = Off is more private. It is for your own control server, given by a name. If the block is on and nothing else finds the server, the DNS of the current network (such as the router) is asked for that one name, at most once in 10 minutes. That DNS server, and whoever can see plain DNS there, learn the name. Only a server with the remembered key is used.
tun-lan = { $os ->
        [windows] The block always closes the local network. The setting for access to it beside the exit node does not change that.
       *[other] Whether the block lets the local network through depends on tailscaled's setting for local network access with an exit node. Its DNS is always closed.
    }
tun-restarts = A change may restart TUN, which ends the connections through it.
tun-not-owner = Only the owner can turn TUN on and change its settings, and only while the state is known.

# Who can connect to this computer
tun-reachable = Programs on this computer may be reachable for devices in your Tailscale network, by its rules. The port protection of the proxy mode does not work here.

# The questions
tun-consequences = Programs of all users of this computer can then connect directly. Sites see your real address, and your provider sees the names of the sites and where you connect. If the service cannot clean up, direct access may still not work.
tun-ask-on = Turn TUN on for the whole computer?
tun-ask-on-text = TUN is experimental and was tested only in virtual machines, so do not rely on it. TUN changes the network of all users. After a restart it turns on again if its service starts. The block has the limits below.
tun-ask-disconnect = Disconnect TUN?
tun-ask-disconnect-text = TUN stays on, but its network ends. If the block is on, there is no internet. Without the block, this happens:
tun-ask-no-exit = Go on without an exit node?
tun-ask-no-exit-text = TUN stays connected to its network, but the internet does not go through it. The block ends too. If tailscaled had lost the exit node, the block stays until you turn TUN off.
tun-ask-no-exit-confirm = Without an exit node
tun-ask-lan = Open the local network?
tun-ask-lan-text = { $os ->
        [windows] Programs can connect to the local network beside the exit node when there is no block. Its devices and its router then see this computer's connections. The block always closes the local network.
       *[other] Programs can connect to the local network beside the exit node, also while the block is on. Its devices and its router then see this computer's connections. Its DNS stays closed while the block is on.
    }
tun-ask-lan-confirm = Open
tun-ask-logout = Log out of TUN?
tun-ask-logout-text = This deletes TUN's login on this computer, with its settings and the choice of the exit node. With that choice the block ends too, also if the control server does not answer. If tailscaled had lost the exit node, the block stays until you turn TUN off.
tun-ask-off = Turn TUN off and allow direct access?
tun-ask-off-text = TUN is turned off and stays off after a restart. The block ends. Its setting stays for the next time.
tun-ask-off-confirm = Turn off and allow
tun-ask-unprotect = Turn the block off?
tun-ask-unprotect-text = If TUN does not work now, direct access is allowed at once. If it works, direct access is allowed after each failure.
tun-ask-unprotect-confirm = Turn off
tun-ask-direct = Allow direct access if TUN does not work?
tun-ask-direct-text = The rules of the block end at once, even if TUN works. After a failure of TUN, programs connect directly.
tun-ask-direct-confirm = Allow direct access
tun-ask-routes = Let tailscaled connect directly while a route is missing?
tun-ask-routes-text = While a route is missing, the server that tailscaled then asks sees your real address, and with DNS over HTTPS also the names that programs look up. TUN is restarted, which ends the connections through it.
tun-ask-lookup = Ask the current network's DNS for your control server?
tun-ask-lookup-text = The DNS server of the current network, and whoever can see plain DNS there, will learn the name of your control server and your real address. That happens only when nothing else finds the server while the block is on. A wrong answer cannot pass another server off as yours, unless its key was already wrong when it was remembered.
tun-ask-lookup-confirm = Allow the question
tun-cancel = Cancel

# The limits of the block. The codes are in go/internal/tunservice/limits.go.
tun-limits = Limits of the block
tun-limits-unknown = The limits are not known until the service answers.
tun-limits-none = The service names no limits. That does not mean that there are none.
tun-other-limit = A limit that this version does not know: { $code }
tun-limit-not_at_boot = When the computer starts, traffic goes directly until the service has set up the block.
tun-limit-boot_needs_unit = When the computer starts, a separate unit sets up the block. If it is off or fails, traffic goes directly until the service starts.
tun-limit-boot_not_known = It is not known whether the block works in the first moments after the computer starts.
tun-limit-other_programs_can_end_it = Another program with an administrator's rights can end the block.
tun-limit-noticed_late = The service notices only after some seconds that the block was removed or changed. Traffic may go directly meanwhile.
tun-limit-gap_after_removal = If the block is removed, traffic goes directly until it is back. A stopped service does not put it back.
tun-limit-root_with_our_group = The block lets out not only tailscaled but any program of root that has TailSocks' group.
tun-limit-root_with_our_mark = The block lets out any program of root that marks its connections as tailscaled does.
tun-limit-tailscaled_without_route = The block lets out all connections of tailscaled. One that belongs in the tunnel may go around it while the system has no route for it.
tun-limit-neighbour_discovery_anywhere = Any program can send IPv6 neighbour discovery packets to any address.
tun-limit-raw_frames = The block does not see what an administrator's program writes directly to a network card.
tun-limit-bridged_frames = The block does not see what a bridge passes on without routing, such as the traffic of a bridged virtual machine.
tun-limit-virtual_machines_not_known = It is not known whether the block covers virtual machines and containers.
tun-limit-earlier_connections = Connections that rules of other programs allowed before the block go on.
tun-limit-lan_closed = The block closes the local network, even if access to it is allowed beside the exit node.
tun-limit-dns_ports_closed = Outside the tunnel, ports 53 and 853 are closed for tailscaled too. Servers and devices that use them cannot be reached there.
tun-limit-control_by_name = While the tunnel does not work, the control server may not be found by its name. TUN may then not come back by itself.
tun-limit-lookup_exception = If the lookup in the current network's DNS is on, the block opens port 53 of that DNS server while a lookup runs, also for a privileged program that can pass for ours.

# Beside the accounts
tun-more = More
tun-details = Details
tun-accounts = TUN and the proxy accounts
tun-accounts-login = TUN has its own, separate login. None of the accounts below is in TUN, and no keys are copied between them.
tun-accounts-ports = The proxy accounts work at the same time as TUN. Their addresses and ports stay the same, and TUN itself opens no proxy ports.
tun-accounts-traffic = The connections of the proxy accounts should go through TUN and its exit node, and stop while the block is on and TUN does not work. This was not tested.
tun-account = { $name }: SOCKS5 { $socks }, HTTP { $http }
tun-accounts-none = There are no proxy accounts.

# The commands
tun-admin = Commands for an administrator
tun-admin-hint = { $os ->
        [windows] TailSocks does not run them, and never asks for more rights or a password. Open a command prompt (cmd, not PowerShell) as administrator and enter the lines in order.
       *[other] TailSocks does not run them, and never asks for a password. Enter the lines in a terminal in order. sudo asks for the password.
    }
tun-copy = Copy
tun-command-install = Install the service
tun-command-install-hint = Once, as an administrator, in the folder "tun" of the TailSocks package. On Windows, first put wintun.dll (amd64, from wintun.net) into that folder. TailSocks never runs these commands itself.
tun-command-take = Make this user the owner of TUN
tun-command-take-hint = If TUN has another owner, or if its settings cannot be read, this turns TUN off and ends its block. The new owner does not get the old one's node, and the settings go back to the defaults.
tun-command-ssh_on = Allow Tailscale SSH
tun-command-ssh_on-hint = With Tailscale SSH, whoever controls the tailnet that TUN is logged in to can log in to this computer as any of its users, also as root. The owner of TUN chooses that tailnet. TUN may restart.
tun-command-ssh_off = Turn Tailscale SSH off
tun-command-ssh_off-hint = TUN may restart.
tun-command-reset = Stop the service, turn TUN off and end the block
tun-command-reset-hint = For when the service does not answer or its owner is not available. Traffic can then go directly. If the second command says that the service still runs, wait and run it again.
tun-command-last_way = End the block if the service's program is gone
tun-command-last_way-hint = This only removes TailSocks' rules. Traffic can then go directly. If the service runs, stop it first, or it sets up the block again.
tun-mac-leaks-title = macOS: partial protection with known leaks
tun-mac-leaks = Leaks: the first seconds after a start, other programs that change pf, a few seconds after its rules are removed.
tun-mac-leaks-more = The pf rules do not stop traffic in these cases: in the first seconds after the computer starts; when another program replaces the main pf rules, puts its own rule before ours or skips a network interface (the state then says "unknown"); and for some seconds after the rules were removed, until the service puts them back. tailscaled itself always gets out.
tun-reveal = Show the command
tun-confirming = Waiting for the confirmation of the system…

# TUN via hev
tun-hev-title = TUN via hev
tun-hev-about = hev-socks5-tunnel sends the traffic of the whole computer into the SOCKS5 proxy of one account. Its tailscaled stays an ordinary proxy without administrator rights; the TUN service runs only hev. Names are resolved by the account (MagicDNS too). While it is on, a guard lets nothing past the tunnel except tailscaled itself, also when hev or the proxy stops. Only one mode of TUN can be on. Not tested on a real system yet.{ $os ->
        [macos] {" "}Known leak on macOS: your own programs that bind to the network interface themselves, and your connections to the local network, can go past the tunnel.
       *[other] {""}
    }
tun-hev-off = Off
tun-hev-guard-unknown = It is not known whether the guard of TUN via hev is still there. Turn it off to be sure.
tun-hev-stopping = TUN via hev is being turned off
tun-hev-running = All traffic goes through { $name } (port { $port })
tun-hev-starting = TUN via hev is starting
tun-hev-blocked = TUN via hev does not run: traffic is blocked until it runs again or is turned off
tun-hev-turn-on = Turn on for this account
tun-hev-turn-off = Turn TUN via hev off
tun-hev-lan = Let programs reach the local network directly
tun-hev-native-on = Turn TUN off first: only one mode can be on.
