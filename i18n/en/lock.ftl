# Messages start with "lock-". They are about Tailnet Lock.

lock-title = Tailnet Lock
lock-line = Signatures of devices
lock-state = Signature checks
lock-state-hint = With Tailnet Lock, a device can only connect to others if a device with a trusted key has signed it. The control server alone cannot add one. This is what this device knows about it.
lock-again = Check again
lock-connect = Only known while the account is connected
lock-on = On
lock-off = Off on this device
lock-off-hint = This device checks no signatures. tailscaled also says this if the lock is on in the tailnet, but its data could not be loaded.
lock-unavailable = Not offered by this server
lock-unavailable-hint = The control server does not offer Tailnet Lock to this device, so it checks no signatures. Headscale does not have the lock. With Tailscale, it depends on the plan.
lock-unclear = The app does not understand the answer

# This device
lock-device = This device
lock-self = Signature
lock-can-sign = Signed, and can sign others
lock-is-signed = Signed
lock-locked-out = Not signed: it cannot reach other devices
lock-key = Key for signing
lock-key-hint = This key is public. So that this device can sign others, pass it on to somebody who adds it to the trusted keys.
lock-no-key = None yet
lock-sign-me = Command for a trusted device
lock-sign-me-hint = It signs this device. Run it on a device with a trusted key.

# The trusted keys
lock-keys = Trusted keys
lock-keys-title = Key { $count }
lock-keys-own = Of this device
lock-keys-auth = Of an auth key
lock-keys-device = Of another device
lock-keys-votes = Votes: { $count }

# Devices that are not let in
lock-waiting = Waiting for a signature
lock-waiting-none = No device is waiting
lock-not-signer = This device cannot sign them
lock-not-signer-hint = Its key is not trusted. “Copy” copies the command that signs the device. Run it on a device with a trusted key.
lock-ask = Sign…
lock-sign = Sign
lock-signing = Signing…
lock-signed = The signature for “{ $name }” was accepted
lock-signed-line = The list changes when tailscaled knows about it
lock-refused = Blocked in spite of a signature
lock-refused-why = They cannot be signed here
lock-refused-hint = The signature of these devices is not accepted. The key that made it may not be trusted any more, the device may have a newer key, or somebody may have copied its keys. tailscaled does not say which of these it is, so find out first. “Copy” copies the key of the device.
lock-more = Devices that are not shown: { $count }

# The question
lock-question = Sign “{ $name }”?
lock-question-changed = This device no longer waits with this key. Close this and look at the list again.
lock-question-means = The signature lets this device into the tailnet. It can then connect to your devices and those of others, as far as the rules of the tailnet allow. This cannot simply be undone here.
lock-question-check = The name can be made up. Compare the whole key with the one on the device itself.

# What is only possible with commands
lock-commands = Other changes
lock-commands-where = Only with Tailscale's own commands
lock-commands-hint = TailSocks does not turn the lock on or off and does not change the trusted keys. Use the official Tailscale program: on a device that has a trusted key, or will have one. To turn the lock on, give it the trusted keys. It then shows secrets for turning the lock off, and only once. Keep them in a safe place. TailSocks never needs them, so never enter them here.
lock-init = Turn the lock on
lock-add = Trust another key
lock-remove = Stop trusting a key
lock-disable = Turn the lock off for everybody
