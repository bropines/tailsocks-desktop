# Messages start with "tv-". They are about sending a login key to a TV.
tv-title = Sign in on a TV
tv-line = Send a login key with the code on its screen
tv-line-runs = A key is being sent, or a TV is waiting for a decision
tv-info = TailSocks on an Android TV shows a QR code for signing in. This computer sends it an encrypted login key, as a phone can. Nothing changes on the TV until someone confirms it there. You will see exactly what happens before anything is sent.

# The code
tv-code = Code
tv-code-info = The QR code contains this text. You can also type or paste it. It is valid for 10 minutes. Only use a code from your own TV’s screen: whoever made the code gets the key.
tv-check = Check the code
tv-check-do = Check
tv-code-other = This is not a TV sign-in code
tv-code-newer = This code is from a newer version of TailSocks. Update TailSocks on this computer
tv-code-damaged = The code is damaged or does not lead to a local network. Read it again

# Where it leads
tv-found = TV
tv-id = Session name
tv-id-info = The TV shows the same name next to the code. If it is different there, this is not your TV’s code, so do not send anything.
tv-lan = In the local network
tv-way = How to send
tv-way-info = First, this computer tries the local network. If the TV does not answer there, it uses the relay. “Local network only” never uses the relay.
tv-way-both = Network, relay
tv-way-lan = Network only
tv-relay = Relay
tv-relay-info = The code only has a relay’s number. The list of relays is at tailcat.dev. If you look up the relay, this site learns your IP address. The site and the relay may be reached through the system’s proxy, but never through an account’s proxy or past your answer to the question. No relay can read the key. The relay cannot be used while TUN is on.
tv-relay-number = Number { $number }. To find out its name, tailcat.dev is asked
tv-relay-lookup = Look up
tv-looking-up = Asking tailcat.dev for the relay…

# The key
tv-key-group = Key
tv-key = Login key
tv-key-info = Use an auth key from your network, or a pre-auth key from Headscale. A one-time key that is valid for one day is safest. You can create one in “Accounts”, “Admin console”, “Keys”. The key is never shown or saved. After you send it, the field is empty, and you have to enter the key again for another try. TailSocks cannot revoke the key.
tv-key-empty = A one-time key is safest
tv-key-known = Login key entered
tv-key-other = Unknown kind of key. It will be sent as it is
tv-key-api = This is an API token. The TV needs an auth key
tv-key-bad = A key only has Latin letters, digits and signs, and no spaces
tv-key-long = This is too long for a key
tv-server = Control server
tv-server-line = Empty keeps the TV’s own server
tv-server-info = Only for a key from a server of your own, such as Headscale. The TV shows the address before someone confirms. This computer does not connect to it.
tv-server-bad = An address looks like this: https://example.com

# Sending
tv-send = Send the key
tv-send-line = A question comes first
tv-send-incomplete = Enter a key, and check the server
tv-send-relay-first = Look up the relay first, or choose “Network only”
tv-send-do = Send…
tv-ask = Send the key to TV { $id }?
tv-ask-yes = Send the key
tv-plan-receiver = The key goes to whoever made this code. TailSocks cannot check whose screen it was on. Only send it if your TV shows the same session name: { $id }.
tv-plan-lan = In the local network: directly to { $addresses }, without any proxy.
tv-plan-relay = Through the relay, from any network: { $relays }.
tv-plan-relay-after = If there is no answer there, through the relay: { $relays }.
tv-plan-sees = The relay and whoever made the code learn this computer’s IP addresses. The relay cannot read the key. The TV and this computer may also connect to each other directly.
tv-plan-insecure = TLS does not check who this relay is. The key is still encrypted.
tv-plan-proxy = The relay may be reached through the system’s proxy: { $proxy }. A direct connection never uses it.
tv-plan-no-proxy = No proxy is set for the relay in this computer’s environment. On Windows, automatic proxy settings of the system may still be used.
tv-plan-outside = This connection goes past the proxies and kill switches of all accounts, even if an exit node is protected.
tv-plan-protected = The kill switch is on, or may be on, for: { $names }. It does not protect this connection.
tv-plan-key-tailscale = Auth key: it adds devices to your network with the rights chosen when it was created. If it can be reused, whoever gets it can add more devices until it expires. TailSocks does not know its settings.
tv-plan-key-client = OAuth client secret: it can do much more than add a device, and often does not expire. Whoever gets it can use all of its rights. A one-time auth key is much safer.
tv-plan-key-headscale = Headscale key: it adds devices to your network. If it can be reused, whoever gets it can add more devices until it expires. TailSocks does not know its settings.
tv-plan-key-other = Unknown kind of key: TailSocks cannot tell what it allows. Whoever gets it can do everything that it allows.
tv-plan-server = The TV also gets the control server: { $server }.
tv-plan-no-server = The TV keeps its own control server.
tv-plan-name = On the TV, this computer is called { $name }.
tv-plan-once = The key is only sent once. Someone has to confirm it on the TV within 3 minutes. You cannot take it back here once the TV has it.
tv-sending = Sending the key…
tv-sending-lan = Sending the key in the local network…
tv-sending-relay = Sending the key through the relay. This can take half a minute…
tv-stop = Stop
tv-offline = The connection to the background program is lost. How it went on is not known right now. Look at the TV

# The digits
tv-compare = Compare the digits with those on the TV, and confirm there
tv-compare-never = If the TV shows other digits, it has someone else’s key. Reject it there.
tv-awaiting = Waiting for the decision on the TV…
tv-over-lan = Sent to { $address }
tv-over-relay = Sent through the relay
tv-stop-waiting = Stop waiting

# How it ended
tv-accepted = Accepted on the TV
tv-refused = The TV did not take the key
tv-not-sent = The key was not sent
tv-unknown = It is not known whether the key was accepted
tv-unknown-do = The TV may have the key. If its screen asks about a key, reject it there.
tv-unknown-revoke = If you are not sure, revoke the key in your network’s admin console.
tv-changed = A kill switch was changed after you said yes, so TailSocks stopped sending.
tv-again = Send another key
tv-end-confirmed = The TV has the key and is signing in. Whether that works, you can see on the TV.
tv-end-rejected = Someone rejected the key on the TV.
tv-end-expired = Nobody confirmed it on the TV in time, so the TV has deleted the key.
tv-end-cancelled = The TV ended the sign-in before anyone decided, and has deleted the key.
tv-end-lost = The TV received the key, but the connection ended before its decision.
tv-end-taken = The TV already has a key from another device. If it is not yours, reject it on the TV.
tv-end-unsupported = The TV cannot use this key. Update TailSocks on both devices.
tv-end-closed = This code no longer works: it has been used, has expired or was closed. Show a new one on the TV.
tv-end-unreachable = The TV did not answer. Check that its code is still on the screen, and that both devices are connected.
tv-end-wrong-network = This computer is not in any of the TV’s networks.
tv-end-relay-unavailable = The TV was not reached in the local network, and the relay could not be used.
tv-end-no-answer = The encrypted key was sent, or sending it had begun, but there was no valid answer.
tv-end-invalid-payload = The key cannot be encrypted for this code. Show a new one on the TV.
tv-end-stopped = You or TailSocks stopped it before anything was sent.
