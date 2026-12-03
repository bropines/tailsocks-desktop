# Messages start with "device-". They are about more details of a device, its
# QR codes, and whose an address is.

# Details
device-ago = { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
} ago
device-group-can = Features
device-relay = Home relay
device-relay-hint = This is the region whose relay the device uses by default. “Connection now” shows what is really used.
device-handshake = Last handshake
device-write = Last sent
device-routes = Subnets
device-peer-api = PeerAPI
device-peer-api-hint = Devices use it among themselves, for example for Taildrop.
device-services = Services
device-services-hint = These are TCP ports that may have a web page. The device reports them and the names of the programs itself, and only some tailnets collect them. A port may be closed to you.
device-user = User
device-created = Added
device-node-key = Public key
device-taildrop = Taildrop
device-taildrop-yes = can receive files
device-ssh = Tailscale SSH
device-ssh-yes = runs there
device-ssh-hint = The device reports this itself. Whether you may connect depends on the rules of the tailnet.
device-capabilities = Capabilities
device-capabilities-hint = These are the names of what the control server gave this device.
device-grants = Access to this device
device-grants-hint = These are the names of what the rules of the tailnet let that device do here, for example in programs on this computer. They do not say which ports are open to it.

# QR codes
device-qr = QR code
device-qr-service = Service on port { $port }
device-qr-where = Only works on devices that can reach this one in the tailnet
device-qr-too-long = This text is too long for a QR code here. Copy it instead.
device-qr-show = Show
device-qr-hint = For the camera of another device. The code is made here and only has this address.
device-qr-internet = Everybody on the internet can open this address
device-qr-tailnet = Devices in the tailnet can open this address if its rules allow it

# Whose an address is
device-who = Whose address is it?
device-who-address = Address
device-who-address-hint = An IP address, or one with a port for a connection, such as 127.0.0.1:50123 or [fd7a::1]:443. A program on this computer sees connections from the tailnet as 127.0.0.1 with a port. While such a connection is open, its device can be found here.
device-who-result = Device
device-who-ask = Find
device-who-found = Found
device-who-nobody = No device was found
device-who-open = Open the device
