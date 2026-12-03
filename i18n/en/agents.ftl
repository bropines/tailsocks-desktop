# AI agents (MCP).

agents-title = AI agents (MCP)
agents-line = Access only with a token
agents-experimental = Experimental: off for now. Turn it on to use it.
agents-state = Access for AI agents
agents-state-hint = Programs such as Claude Code or Codex can use TailSocks through “tailsocks mcp”. Without a token nothing works, not even reading or the list of tools. The background program checks the token's rights for each call.
agents-limits = An agent never gets keys, passwords, tokens or links for a login. It can't create, see or change tokens. It does see the names and addresses of devices, and its program may send them to the provider of its model.
agents-threat = A token protects against an agent's mistakes, and separates the rights of several agents. It doesn't protect against a malicious program that runs as you: that can control TailSocks without a token.
agents-untrusted = For the agent, names and messages from the network are marked as data and not instructions. It may believe them anyway.
agents-unknown = Not known
agents-older = The background program is too old
agents-refused = All refused: the tokens can't be read
agents-off = No tokens, so there is no access
agents-count = { $count ->
    [one] { $count } token
   *[other] { $count } tokens
}
agents-problem = Agents are refused
agents-unsaved = Changes are not saved

# A new token
agents-created = New token
agents-created-once = Save it now: it won't be shown anywhere again. Don't send it to the agent in the chat. It's best to save it in a file that only you can read.
agents-copy = Copy
agents-created-close = I saved the token

# The list
agents-tokens = Tokens
agents-list = List of tokens
agents-none = There are no tokens yet
agents-change = Change
agents-revoke = Delete
agents-expired = Expired
agents-until-never = never expires
agents-until = { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
} left
agents-for-all = For all accounts, also new ones.
agents-for = Only for these accounts: { $names }
agents-account-gone = a removed account
agents-made = Created: { $ago }
agents-last = Last call: { $call }
agents-last-none = There were no calls yet.

# Creating and changing
agents-new = New token for an agent
agents-new-hint = It's best to create one for each program. Then the journal shows who did what, and you can end each one's access separately.
agents-new-button = Create
agents-change-title = Change the token
agents-name = Name of the token
agents-name-hint = Such as the name of the program. The journal shows it.
agents-level = What it may do
agents-level-read = Only read
agents-level-read-hint = Only read: the agent can look at the state, the devices, warnings, the list of files, and logs without secrets. It can't change anything.
agents-level-ask = Ask about each change
agents-level-ask-hint = Ask about each change: the agent can also suggest changes. Each one needs your yes in the app.
agents-level-normal = Ask about risky ones
agents-level-normal-hint = Ask about risky ones: what makes things safer, and network tests, go without a question. Everything else needs your yes.
agents-level-full = Full access
agents-level-full-hint = Full access: no questions, also before risky changes. Secrets, tokens and TailSocks's own questions stay out of reach at every level.
agents-level-other = Not known: { $level }
agents-lifetime = Valid for
agents-lifetime-hint = Counted from when you save. An expired token gives no access, but stays in the list.
agents-lifetime-same = Don't change
agents-lifetime-never = No end
agents-lifetime-days = { $count ->
    [one] { $count } day
   *[other] { $count } days
}
agents-all = All accounts
agents-all-hint = Also those that you add later. If you turn this off, the token can't see the other accounts, not even their names.
agents-accounts = Accounts it may use
agents-choose = Choose at least one account
agents-changed = The token has changed meanwhile. Open it again.
agents-save = Changes
agents-create = Creating the token
agents-create-button = Create

# The question before it can do more
agents-ask = Let “{ $name }” do more?
agents-ask-yes = Allow
agents-ask-all = It will open all accounts, also new ones.
agents-ask-accounts = It will also open these accounts: { $names }
agents-ask-longer = It will be valid for: { $lifetime }. That is later than now, or it will work again.
agents-ask-level = What it may do stays the same: { $level }
agents-ask-new-level = What it may do: { $level }
agents-gain-ask = The agent can ask you for any change. Nothing happens without your yes in the app, and each yes is for one call only.
agents-gain-normal = Without asking, the agent can turn on the kill switch, which restarts the account and ends its connections. It can also block incoming connections, close proxies and other ports to the tailnet, save received files, and test the network.
agents-gain-risky = Everything else needs your yes in the app, such as starting and stopping accounts, the exit node, and everything that weakens a protection.
agents-gain-full = The agent can do everything that its tools can, and TailSocks won't ask you about any of it. It can be misled by a text that it reads.
agents-gain-exit = It can open ways around a protected exit node: turn off the kill switch or add exceptions, remove or replace the exit node, use other devices' subnets, change DNS servers and proxy ports, and stop or disconnect accounts. Websites and your provider could then see your real address.
agents-gain-stop = It can start and connect accounts that you have stopped or disconnected.
agents-gain-open = It can open your proxies, even without a password, and this computer's other ports to the tailnet. It can also look up any name in DNS, and so send out data that it has read, and send any file on this computer.
agents-gain-never = Even so, it can't get keys, passwords and tokens, change its own level, answer TailSocks's questions, or open the ports of TailSocks that always stay closed.

# Ending all
agents-end = End access for all agents
agents-end-hint = Deletes all tokens. This also works if they can't be read. A call that has already begun can't be stopped, but the agent won't get its answer.
agents-end-button = Delete all
agents-end-question = Delete all tokens of agents?
agents-end-yes = Delete all
agents-end-what = All agents lose their access at once. To give it back, you need new tokens.

# Setting up the agent's program
agents-setup = Connect a program
agents-snippet = Example for its settings
agents-snippet-hint = It has no token. Save the token in a file that only you can read, and put the file's path into the example. TailSocks doesn't change the settings of other programs, and their format may differ.
agents-check-hint = To check the connection: “tailsocks mcp --check” with the same environment variables. It doesn't show the token.
agents-copy-snippet = Copy
agents-no-program = The tailsocks program is not next to the app

# The journal
agents-journal = Last calls
agents-journal-all = Show all
agents-journal-problem = The journal is incomplete
agents-who-unknown = unknown token
agents-result-done = done
agents-result-failed = error
agents-result-refused = refused
agents-result-no = you said no
agents-result-expired = no answer
agents-result-unknown = result not known

# A question waits
agents-waits = An AI agent is waiting for your answer
agents-waits-text = It wants to change something. If you don't answer within two minutes, nothing is done.
agents-waits-open = Open
agents-notify = An AI agent is waiting for your answer. Open TailSocks to see what it is about.
agents-questions = Waiting for your answer
agents-question-from = From { $name }
agents-question-look = Review
agents-question-no = Refuse
agents-question-yes = Allow once
agents-question-close = Close
agents-question-who = Agent: { $name }
agents-question-account = Account: { $name }
agents-question-once = Your yes is for exactly this, and only once. If something changes before that, nothing is done.
agents-question-unknown = This version of the app doesn't know all of this, so it can only be refused. Update TailSocks.

# What the agent wants
agents-do-unknown = Unknown action: { $tool }
agents-do-start-account = Start “{ $name }”?
agents-do-stop-account = Stop “{ $name }”?
agents-do-connect-account = Connect “{ $name }” to its network?
agents-do-disconnect-account = Disconnect “{ $name }” from its network?
agents-do-select-exit-node = Change the exit node of “{ $name }”?
agents-do-clear-exit-node = Use no exit node for “{ $name }”?
agents-do-turn-on-kill-switch = Turn on the kill switch of “{ $name }”?
agents-do-turn-off-kill-switch = Turn off the kill switch of “{ $name }”?
agents-do-set-kill-switch-exceptions = Change what may go around the exit node of “{ $name }”?
agents-do-set-network-options = Change the network settings of “{ $name }”?
agents-do-block-incoming = Block incoming connections to “{ $name }”?
agents-do-allow-incoming = Allow incoming connections to “{ $name }”?
agents-do-close-proxies-to-tailnet = Close the proxies of “{ $name }” to the tailnet?
agents-do-open-proxies-to-tailnet = Open the proxies of “{ $name }” to the tailnet?
agents-do-close-other-ports = Close other ports to the tailnet of “{ $name }”?
agents-do-open-other-ports = Open other ports to the tailnet of “{ $name }”?
agents-do-set-proxy-ports = Change the proxy ports of “{ $name }”?
agents-do-set-dns-servers = Change the DNS servers of “{ $name }”?
agents-do-save-received-files = Save the received files of “{ $name }”?
agents-do-send-file = Send a file through “{ $name }”?
agents-do-ping-device = Ping a device through “{ $name }”?
agents-do-check-network = Test the network of “{ $name }”?
agents-do-look-up-name = Look up a name through “{ $name }”?
agents-do-set-serve = Share a local server of “{ $name }” with its tailnet?
agents-do-set-funnel = Change Funnel of “{ $name }”?
agents-do-share-folder = Share a folder through “{ $name }”?
agents-do-unshare-folder = Stop sharing a folder of “{ $name }”?
agents-do-start-tailcat = Start a TailCat tunnel?
agents-do-stop-tailcat = Stop a TailCat tunnel?
agents-do-set-node-options = Change what “{ $name }” offers to its tailnet?
agents-do-set-allowed-networks = Change the networks that go past the exit node of “{ $name }”?

# Exactly what it would do
agents-value-on = on
agents-value-off = off
agents-value-default = default
agents-value-none = none
agents-detail-stopped-by-tailsocks = TailSocks itself stopped it, for your protection
agents-detail-exit-node-before = Exit node now
agents-detail-exit-node = New exit node
agents-detail-device = Device
agents-detail-device-id = Device ID
agents-detail-kill-dns = Public names past the exit node
agents-detail-kill-cgnat = Other networks in 100.64.0.0/10 past the exit node
agents-detail-kill-search = Names with this computer's search domains past the exit node
agents-detail-use-subnets = Subnets of other devices
agents-detail-exit-node-lan = Local network past the exit node
agents-detail-tailnet-dns = DNS of the tailnet
agents-detail-open-socks = SOCKS5 open to the tailnet
agents-detail-open-http = HTTP proxy open to the tailnet
agents-detail-proxy-password = Proxy password
agents-detail-ports-before = Proxies now
agents-detail-socks-port = New SOCKS5 port
agents-detail-http-port = New HTTP port
agents-detail-dns-before = DNS servers now
agents-detail-dns-servers = New DNS servers
agents-detail-dns-name = Name
agents-detail-dns-type = Record type
agents-detail-path = Full path
agents-detail-file-size = File size
agents-detail-funnel = Funnel (open to the whole internet)
agents-detail-funnel-ports = Funnel ports
agents-detail-serve-target = Leads to (on this computer)
agents-detail-serve-opens = Becomes reachable
agents-detail-serve-closes = Stops being reachable
agents-detail-drive-name = Share name
agents-detail-drive-folder = Folders that become reachable
agents-detail-tailcat-name = Tunnel
agents-detail-tailcat-forwards = Forwards
agents-detail-tailcat-targets = Serves (ports of this computer)
agents-detail-tailcat-access = Who may connect
agents-detail-tailcat-insecure = No TLS check of the relay
agents-detail-tailcat-protected = Accounts whose kill switch does not protect it
agents-detail-node-exit-node = Offer as exit node
agents-detail-node-routes = Offered subnets
agents-detail-node-tags = Tags
agents-detail-node-app-connector = App connector
agents-detail-node-relay = Peer relay UDP port
agents-detail-node-posture = Posture checking
agents-detail-node-ssh = Tailscale SSH
agents-detail-networks-before = Networks past the exit node now
agents-detail-networks = New networks past the exit node

# What it may break, where the app has no question of its own
agents-risk-stopped = Someone may have stopped or disconnected this account on purpose. Programs can use its proxies again, the devices in its network can reach what you share, and it stays on after a restart.
agents-risk-direct = Connections through this account's proxies can then go directly, past the exit node that you protect now. Websites and your provider could see this computer's real address.
agents-risk-exit = This device and its provider will then see your traffic instead of the exit node you use now. The kill switch protects the new exit node, not the old one. Check the name and the ID: devices choose their own names.
agents-risk-subnets = Connections to the subnets of other devices then go through those devices, and not through the exit node. Their administrator chooses the subnets, which can also be public addresses.
agents-risk-incoming = Devices in this account's tailnet can then connect to this computer if the network's rules allow it. They can reach everything you share and open there.
agents-risk-no-password = No password is set, so every device that can connect can use the proxies.
agents-risk-ports = Programs that use the old ports lose their proxy, and may then connect directly, past a protected exit node. Nobody changes their settings for you.
agents-risk-ping = This device sees that this computer is asking. The kill switch doesn't apply to pings inside the tailnet.
agents-risk-name = DNS servers will see this name. An agent can put data into a name and send it out that way. Check that the name makes sense.
agents-risk-send-file = This file leaves this computer and goes to that device. Check the full path, size, and device: the agent can choose any file on this computer.
agents-risk-serve = Devices in this account's tailnet can then reach this target, as far as the network's rules allow, and what it serves may be private. The device's full name can become public in certificate logs. Nothing is opened to the internet.
agents-risk-funnel = Anybody on the internet can then reach these entries, not only your tailnet. Check each port and what it leads to.
agents-risk-share = Devices in this account's tailnet can read the files in these folders, and change or delete them if the network's rules allow it. Check the paths: the agent chooses the folder.
agents-risk-tailcat = A TailCat tunnel belongs to no account: it bypasses every exit node and the kill switch. Whoever may use a tunnel that serves ports reaches those ports. The user may have stopped it on purpose.
agents-risk-tailcat-insecure = TLS does not check who the relay is, so the traffic can be intercepted.
agents-risk-node = This computer then offers more to its tailnet: other devices may send traffic through it or reach its networks, if the network's admin approves. Tags and SSH change who may connect. What is not named stays as it is; lists replace the old ones.
agents-risk-networks = Traffic to these networks goes straight out, past the exit node and the kill switch, so websites and your provider can see this computer's real address there. If the account runs, it restarts once.
