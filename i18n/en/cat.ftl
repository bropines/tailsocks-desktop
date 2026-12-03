# Messages start with "cat-". They are about more of TailCat: the tailcat
# command, the events, the clients and the QR code. The rest is in tailcat.ftl.
cat-command = tailcat command
cat-command-info = It reaches the same server from another computer with the program tailcat, or from TailSocks with “Paste” or on a phone. It contains the address, which is a secret. Another program may be able to read what you copy. A SOCKS5 proxy started like this has no password.

# Paste
cat-paste = Address or tailcat command
cat-paste-info = TailSocks reads the copied text only as data and never runs it. It understands a TailCat address and the commands “tailcat forward” and “tailcat socks”, including several lines for the same server. Anything else is refused. Filling in the form saves and starts nothing. The ports always listen only on 127.0.0.1, and a SOCKS5 proxy always gets a password.
cat-paste-do = Paste
cat-paste-done = Filled in. Check it before saving
cat-paste-empty = There is no text in the clipboard
cat-paste-long = This text is too long
cat-paste-none = This is no TailCat address or command for it
cat-paste-other = Only “tailcat forward” and “tailcat socks” can be used here
cat-paste-option = The command has an option that TailSocks does not support
cat-paste-lan = The command opens a port to the network, TailSocks does not
cat-paste-program = The command also starts a program, TailSocks does not
cat-paste-ports = A port in the command is missing or wrong
cat-paste-any-port = Port 0 means any free port. Choose one here
cat-paste-two = The text has more than one server
cat-paste-two-proxies = The text has more than one SOCKS5 port

# Events
cat-events = Events
cat-events-line = Since the background program started
cat-events-info = The last 50 changes that TailSocks has seen itself. They are only kept in memory. The log of the TailCat library is not shown: it has addresses and keys.
cat-events-show = Show
cat-events-hide = Hide
cat-events-none = There are no events yet
cat-events-serving = Running
cat-events-direct = directly
cat-events-relay = through a relay

# Clients
cat-state-clients = Running. Open connections: { $count }, clients with them: { $clients }

# The QR code
cat-qr = QR code of the address
cat-qr-info = TailSocks on a phone or another computer can read it. The code has the address, which is a secret. It is only shown while you see this page, and is not saved.
cat-qr-show = Show…
cat-qr-ask = Show the code with the secret address?
cat-qr-ask-anyone = Anyone who gets the address can use these ports of this computer: { $ports }. A photo of the code is enough, and they can pass it on. The address works until you create another one.
cat-qr-ask-unknown = TailSocks does not know whom that server lets in. If it lets in anyone, a photo of this code is enough to use it. Only its owner can create another address.
cat-qr-yes = Show the code
cat-qr-title = Address of “{ $name }”
cat-qr-listed = This code alone is not enough. The server also needs a listed key of the client. Still keep the code secret: if you let anyone in later, it will be enough.
cat-qr-anyone = This code is all that someone needs. Make sure that nobody else can see your screen.
cat-qr-unknown = This code may be all that someone needs. Make sure that nobody else can see your screen.
cat-qr-long = The address is too long for a QR code. You can still copy it.
