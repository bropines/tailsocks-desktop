# Messages start with "accounts-".

accounts-several = All accounts can be connected at the same time.
accounts-buttons = “Disconnect” leaves the tailnet, but the proxy keeps running. “Stop” ends the proxy too, and you stay logged in.
accounts-choose = Show on the other pages
accounts-chosen = Shown on the other pages
accounts-choose-exit = Choose an exit node
accounts-settings = Account settings
accounts-more = More actions: { $name }
accounts-failed = This could not be done with the account

accounts-state-stopped = Stopped
accounts-state-starting = Starting…
accounts-state-waiting = Something went wrong. It will start again soon.
accounts-state-failed = It does not work and will not start again by itself
accounts-state-no-state = Waiting for the control server. If this takes long, log in again.
accounts-state-needs-login = You need to log in
accounts-state-needs-approval = Waiting until an administrator of the tailnet approves this device
accounts-state-disconnected = Disconnected
accounts-state-connecting = Connecting…
accounts-state-connected = Connected
accounts-state-other-user = Another user of this computer is using it
accounts-state-unknown = Unknown state: { $state }
accounts-last-known = Last known state: { $state }

accounts-start = Start
accounts-start-hint = Starts this account and its proxy
accounts-stop = Stop
accounts-stop-hint = Ends this account and its proxy. You stay logged in.
accounts-connect = Connect
accounts-connect-hint = Connects to the tailnet
accounts-disconnect = Disconnect
accounts-disconnect-hint = Disconnects from the tailnet. The proxy keeps running but cannot reach the tailnet.

accounts-direct = Until you log in, programs connect directly
accounts-login-direct = You are not logged in. Until you are, programs that use this account's proxy connect directly, without Tailscale. To prevent this, stop the account.
accounts-login = Log in
accounts-login-hint = Gets a link for logging in with the browser
accounts-login-sent = Waiting for the control server…
accounts-open-browser = Open in browser
accounts-new-link = Get a new link
accounts-new-link-title = Get a new link for “{ $name }”?
accounts-new-link-text = This interrupts the login that is under way, and its link may stop working.
accounts-with-key = Log in with an auth key
accounts-key-hint = TailSocks uses the key once and does not save it.

accounts-socks = SOCKS5
accounts-http = HTTP
accounts-copy = Copy
accounts-copied = Copied
accounts-close = Close
accounts-cancel = Cancel

accounts-add = Add account
accounts-new = New account
accounts-name = Name
accounts-own-server = My own server, such as Headscale
accounts-server-address = Address of the control server (http:// or https://)
accounts-more-options = Advanced
accounts-with-proxy = A proxy for the control server is chosen
accounts-add-start = Add and start
accounts-unclear-answer = It is not certain that the account was added. The answer cannot be read:

accounts-remove = Remove…
accounts-remove-title = Remove “{ $name }”?
accounts-remove-keys = This computer deletes the account's keys. This cannot be undone: to use the account here again, you will have to add it and log in as a new device.
accounts-remove-device = This device stays in the tailnet until you remove it there, for example in the control server's admin panel.
accounts-remove-stop-first = Only a stopped account can be removed. Stop it first.
accounts-remove-now = Remove
