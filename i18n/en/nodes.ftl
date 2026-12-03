# Messages start with "nodes-". They are about details of devices, and the
# suggested exit node.

# Rows and details
nodes-seen = seen { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
} ago
nodes-size = { $amount } { $unit ->
    [b] B
    [kb] kB
    [mb] MB
    [gb] GB
   *[tb] TB
}
nodes-expired = key expired
nodes-shared-in = shared with you
nodes-shared-out = may only connect to your devices
nodes-way-direct = direct
nodes-way-relay = relay
nodes-way-peer-relay = peer relay
nodes-way-idle = idle
nodes-way-unknown = not known

# Details
nodes-group-way = Connection
nodes-group-addresses = Name and addresses
nodes-group-owner = Owner and access
nodes-group-system = About the device
nodes-gone = This device is not in the network any more.
nodes-not-known = not known
nodes-name = Full name
nodes-state = State
nodes-way = Connection now
nodes-received = Received
nodes-sent = Sent
nodes-addresses = Addresses
nodes-owner = Owner
nodes-tags = Tags
nodes-shared = Sharing
nodes-key = Key
nodes-key-never = does not expire
nodes-key-over = the time is over
nodes-key-in = expires in { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
}
nodes-system = System
nodes-model = Model
nodes-program = Program
nodes-version = Tailscale version
nodes-exit-node = Exit node
nodes-exit-node-offered = offered
nodes-id = ID
nodes-way-problem = The current connection is not known: { $reason }
nodes-more-problem = More about the system is not known: { $reason }

# Copy as…
nodes-copy-http = HTTP address
nodes-copy-https = HTTPS address
nodes-copy-ssh-cmd = SSH command for Command Prompt
nodes-copy-ssh-powershell = SSH command for PowerShell
nodes-url-note = Only works in programs that use this account's proxy: SOCKS5 { $proxy }.
nodes-ssh-note = Connects only through this account's proxy. TailSocks must be on.
nodes-ssh-windows-note = For the OpenSSH that comes with Windows. Connects only through this account's proxy. TailSocks must be on.
nodes-ssh-missing = The program “tailsocks” is missing next to the app, or its path cannot be used, so this is another command.

# The suggested exit node
nodes-suggest = Suggested exit node
nodes-suggest-ask = Suggest
nodes-suggest-hint = Asks for a good exit node, but does not select it.
nodes-suggest-asking = Asking…
nodes-suggest-long = This takes longer than usual…
nodes-suggest-found = Suggested: { $name }
nodes-suggest-nearest = tailscaled does not say why. It usually chooses the exit node with the nearest relay or the nearest place. If several are equal, it chooses any of them.
nodes-suggest-priority = tailscaled does not say why. In this network it chooses by priorities from the control server.
nodes-suggest-no-reason = tailscaled does not say why.
nodes-suggest-use = Use it
nodes-suggest-selected = { $name } is already selected
nodes-suggest-changed = { $name } can no longer be used
nodes-suggest-none = The server suggests none
nodes-suggest-none-info = The control server recommends no exit node that can be reached now. Not every control server recommends exit nodes. You can still select one below.
nodes-suggest-not-ready = Not measured yet, try again in a few seconds
nodes-suggest-not-ready-info = tailscaled has not measured the connection yet.
nodes-suggest-unavailable = This tailscaled cannot suggest exit nodes
nodes-suggest-unknown = The app does not understand the answer
nodes-suggest-unknown-info = Update TailSocks.
nodes-suggest-failed = No suggestion: { $reason }
nodes-suggest-again = Ask again
