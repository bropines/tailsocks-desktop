# Messages start with "aserver-". They are about what only a Headscale has.
aserver-title = Server
aserver-register = A device that waits
aserver-link = Link or key
aserver-link-info =
    The device shows it while it waits, for example after "tailscale up". Headscale's command for it works too.
    For a QR code, use the page that reads them, copy the link, and paste it here. TailSocks never opens the link. Only use one that you have just seen on the device itself.
aserver-owner-info = The device will belong to this user.
aserver-let-in = Let it in
aserver-let-in-info = First you will see what would happen.
aserver-refuse = Refuse it
aserver-refuse-info = The device can't join the tailnet with this key. It can ask again with another one.
aserver-needs-029 = Needs Headscale 0.29 or newer. Without your yes, the device stays out anyway.
aserver-asks-server = Server: { $value }
aserver-asks-link = Server in the link: { $value }
aserver-asks-user = User: { $value }
aserver-asks-key = End of the key: { $value }
aserver-device = Device: { $value }
aserver-understood = I have checked that this link is for this server
aserver-keys = API keys
aserver-no-keys = The server shows no keys
aserver-key-no-end = The server doesn't say when it ends
aserver-key-unsure = TailSocks can't tell which key this profile uses, so none can be ended here
aserver-key-create = New API key
aserver-key-create-info = For programs that manage the server. You will see the key only once.
aserver-key-days-info = After this time, the key stops working.
aserver-key-valid = Valid for { $days } d
aserver-key-understood = I understand that this key can do everything on the server
aserver-key-new = The new API key
aserver-key-lost = The window was hidden, so TailSocks has forgotten the new key. If it is in the list, end it and make another one.
