# The admin console: what waits, the logs and the services of a tailnet
apages-span = { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
}
apages-read = Read

apages-attention = Attention
apages-attention-read = Read everything
apages-attention-line = Devices, users and keys
apages-attention-info = Until you refresh, this page only uses lists that TailSocks has already read. It then says nothing about lists that are more than 15 minutes old. Keys and sign-ins are shown from 7 days before they end to 7 days after.
apages-not-all = Not everything is known, so more may wait.
apages-nothing = Nothing waits for you
apages-parts = What this is based on
apages-known = Known

admin-part-devices = Devices
admin-part-users = Users
admin-part-keys = Keys
admin-part-credential = This profile's token or key
admin-part-server-keys = The server's API keys

admin-unsure-missing = Not read yet
admin-unsure-old = Too old to say what waits now
admin-unsure-partial = Entries are missing from this list
admin-unsure-failed = The last time, it could not be read
admin-unsure-approval = For some entries, it's not known whether they are approved
admin-unsure-routes = The routes of some devices are not known
admin-unsure-server = This server never says all of this
admin-unsure-own-key = It's not known which key this profile uses
admin-unsure-expiry = The server doesn't say when a key ends

admin-wait-device-approval = The device needs approval
admin-wait-user-approval = The user needs approval
admin-wait-credential-refused = The server refuses the token or key of this profile. Enter a new one
admin-wait-credential-expiry = The token or key of this profile
admin-wait-server-key-expiry = An API key of the server
admin-wait-device-expiry = The device's sign-in
admin-wait-key-expiry = An auth key
admin-wait-lock-error = Tailnet Lock blocks this device
admin-wait-copied = Several computers use the key of this device
admin-wait-routes = Routes that wait for approval
admin-wait-update = There is a newer version

apages-logs = Logs
apages-audit = Changes
apages-flows = Connections
apages-log-period = Period
apages-log-read = Read the log
apages-log-info = TailSocks reads the log only when you click, and doesn't save it to disk. It shows up to 1000 entries at a time, newest first. Tailscale's plan and the rights of the token decide whether the log can be read. The log of connections must be turned on in the tailnet's settings. Addresses are shown only with their host, and keys and passwords are hidden.
apages-log-range = What was read: from { $from } to { $until }
apages-log-rest = Only a part of the period was read.
apages-log-older = Older entries
apages-log-other = This log was read with other filters.
apages-log-actor = Who
apages-log-actor-info = A part of a login or name, or an ID.
apages-log-target = What was changed
apages-log-target-info = A part of the name or ID.
apages-log-event = Event
apages-log-event-info = For example NODE.UPDATE or NODE.UPDATE.MACHINE_NAME.
apages-log-time = Time
apages-log-property = Property
apages-log-origin = Made in
apages-log-details = Details
apages-log-changes = What has changed
apages-audit-empty = No changes in this period
apages-flows-empty = No connections in this period
apages-flows-none = There are no entries, but that doesn't mean there was no traffic.
apages-flows-off = Tailscale's log of connections is off now. Entries are from when it was on.
apages-flows-unknown = TailSocks can't tell whether Tailscale's log of connections is on.
apages-flow-from = From
apages-flow-to = To
apages-flow-device = Device
apages-flow-kind = Path
apages-flow-protocol = Protocol
apages-flow-traffic = Sent and received

admin-flow-virtual = Inside the tailnet
admin-flow-subnet = Subnet router
admin-flow-exit = Exit node
admin-flow-physical = Encrypted packets

admin-action-login = Signed in
admin-action-logout = Signed out
admin-action-create = Created
admin-action-update = Changed
admin-action-delete = Deleted
admin-action-cancel = Cancelled
admin-action-revoke = Revoked
admin-action-approve = Approved
admin-action-suspend = Suspended
admin-action-restore = Restored
admin-action-enable = Turned on
admin-action-disable = Turned off
admin-action-accept = Accepted
admin-action-expired = Expired
admin-action-verify = Verified
admin-action-invite = Invited
admin-action-join = Joined
admin-action-leave = Left
admin-action-resend = Sent again

admin-target-tailnet = Tailnet
admin-target-user = User
admin-target-group = Group
admin-target-node = Device
admin-target-api-key = Key
admin-target-invite = Invitation
admin-target-share = Shared device
admin-target-billing = Billing
admin-target-admin-console = Admin console
admin-target-webhook-endpoint = Webhook
admin-target-failed-request = Failed request

admin-actor-user = user
admin-actor-node = device
admin-actor-oauth-client = OAuth client
admin-actor-automated-worker = automatic
admin-actor-logstream = log stream
admin-actor-scim = SCIM

admin-origin-admin-console = Admin console
admin-origin-config-api = API
admin-origin-control = Control server
admin-origin-identity-provider = Identity provider
admin-origin-node = Device
admin-origin-support-request = Support request

admin-property-acl = Access policy
admin-property-acl-tags = Tags
admin-property-address = Address
admin-property-allowed-ips = Routes
admin-property-auto-approved-routes = Routes approved automatically
admin-property-attributes = Attributes
admin-property-dns-config = DNS
admin-property-email = Email
admin-property-exit-node = Exit node
admin-property-feature = Feature
admin-property-file-sharing = Taildrop
admin-property-https = HTTPS
admin-property-key-expiry = Key expiry
admin-property-key-expiry-time = Key expiry
admin-property-magic-dns = MagicDNS
admin-property-machine-approval-needed = Device approval
admin-property-machine-auth-needed = Device approval
admin-property-user-approval-required = User approval
admin-property-machine-name = Name
admin-property-max-key-duration = How long keys are valid
admin-property-network-flow-logging = Log of connections
admin-property-node-share = Shared device
admin-property-tailnet-invite = Invitation
admin-property-posture-integration = Device checks
admin-property-user-role = Role
admin-property-subscribed-events = Webhook events
admin-property-secret = Secret
admin-property-tka = Tailnet Lock

apages-users-all = All
apages-ipv4 = IPv4 address
apages-ipv4-info = One from 100.64.0.0/10 that nothing else has. Tailscale keeps some of them for itself.
apages-reset-name = Reset the name
apages-reset-name-info = The device's name then follows its own hostname again.
admin-do-device-ipv4 = Change the IPv4 address of a device
admin-do-device-reset-name = Reset the name of a device
admin-effect-device-ipv4 = Connections to this device break. Others reach it only at the new address, and rules in the access policy with the old address no longer apply to it. Some programs may still use the old address for a while.
admin-effect-device-reset-name = The device gets a name made from its hostname again. If another device already has that name, Tailscale adds a number. Links and settings with the old name stop working.

apages-services = Services
apages-svc-width = tcp:60000-65535 +99
apages-svc-new = New service
apages-svc-new-info = A service has its own name and address in the tailnet, and one or more devices can serve it. The access policy decides who can reach it. To serve it from this computer, use its page for shared services.
apages-svc-name = Name
apages-svc-name-info = Small letters, digits and -. "web" becomes "svc:web".
apages-svc-ports = Ports
apages-svc-ports-info = Separate them with commas, for example 443 or tcp:8000-8010. With do-not-validate, devices can serve any port.
apages-svc-tags-info = Separate them with commas. Rules in the access policy can use these tags.
apages-svc-display = Name to show
apages-svc-display-info = Up to 64 characters. It can be empty.
apages-svc-comment = Comment
apages-svc-comment-info = Up to 200 characters. It can be empty.
apages-svc-ip = IPv4 address
apages-svc-ip-info = Leave it empty to let Tailscale choose one. It can't be changed here later.
apages-svc-ips = Addresses
apages-svc-hosts = Devices that offer the service
apages-svc-no-hosts = No device offers this service.
apages-svc-approved = Approved
apages-svc-approve = Approve
apages-svc-unapprove = Remove approval
apages-svc-rename = Name of the service
apages-svc-rename-info = The old name stops working for everyone at once.
apages-svc-delete = Delete the service
apages-svc-delete-info = Nobody can reach it any more.

admin-do-service-create = Create a service
admin-do-service-edit = Change a service
admin-do-service-rename = Rename a service
admin-do-service-delete = Delete a service
admin-do-service-approve = Approve a device for a service
admin-do-service-unapprove = Remove a device's approval for a service

admin-effect-service-create = The service gets its own name and address in the tailnet. Once a device serves it, the access policy decides who can reach it.
admin-effect-service-edit = This is for all devices that serve it. If the ports change, those devices must serve the new ones. Rules in the access policy that use its tags can apply differently.
admin-effect-service-rename = The old name stops working for everyone at once. Devices that serve it, and rules in the access policy that use the old name, have to be changed too.
admin-effect-service-delete = Its name and address stop working for everyone. This can't be undone, and a new service can get another address.
admin-effect-service-approve = This device can then receive the traffic of everyone who is allowed to reach the service.
admin-effect-service-unapprove = This device gets no more traffic for the service.

admin-warn-any-port = Its devices can serve any port, not only those listed.
admin-warn-hosts = Devices that are, or may be, approved for it: { $count }
admin-warn-hosts-unsure = It's not known which devices serve it.
admin-warn-last-host = This is its only approved device. Nobody will be able to use the service.
