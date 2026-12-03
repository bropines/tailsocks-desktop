# Managing this computer from a phone. "Tailnet" is the account's network.

managed-title = Managing this computer
managed-line = From paired devices
managed-on = Let paired devices manage this computer
managed-on-hint = Devices of this account's tailnet that you pair with a code can manage this account here. It is off for each account until you turn it on.
managed-older = The background program is too old for this
managed-from = { $count ->
    [one] Can be managed from { $count } device
   *[other] Can be managed from { $count } devices
}

# States
managed-state-unknown = Not known
managed-state-off = Off
managed-state-off-unsaved = Off, but it may come back after a restart
managed-state-unsaved = Off, but the pairings are not saved
managed-state-no-incoming = On, but incoming connections are blocked
managed-state-open = Open to the tailnet: port 28115
managed-state-waiting = On, and waits until the account runs
managed-state-starting = Turning on
managed-state-failed = On, but it does not work
managed-turning-on = Checking and turning on…
managed-needs-account = Connect the account first
managed-problem = Managing: what is wrong
managed-unsaved = The pairings are not saved
managed-unsaved-hint = It is tried again. Until then, a removed device may be able to get in again after a restart of TailSocks.
managed-unreachable = No device can reach it
managed-off = Turn it off
managed-off-hint = This also works while it is being turned on. If it could not be recorded before, it is tried again.
managed-off-button = Turn off

# The question before it is on
managed-on-question = Let paired devices manage “{ $name }”?
managed-on-who = Every device that the rules of this account's tailnet allow can then reach port 28115 of this computer. While a pairing code is shown, it can also try codes.
managed-on-again = { $count ->
    [one] { $count } device is still paired from before. It can manage this computer again at once.
   *[other] { $count } devices are still paired from before. They can manage this computer again at once.
}
managed-on-port = If the port protection is on, the tailnet cannot reach other programs here on port 28115.
managed-on-tun = This is only for the proxy mode. In the TUN mode it does nothing and opens nothing.
managed-on-yes = Turn on
managed-unknown-rights = What a paired device may do is not known yet. Please wait.
managed-rights-owner = Your own devices become owners. An owner can: { $all }.
managed-rights-guest = Devices of other people and devices with tags become guests. A guest can: { $all }.
managed-can-status = see the state of this account, its exit node and the warnings, and this computer's name, system and versions
managed-can-unpair = end its own pairing
managed-can-identify = show its name here
managed-can-exit-nodes = see which exit nodes this account can use
managed-can-exit-node-set = choose this account's exit node, so that its traffic goes through that device
managed-can-exit-node-clear = turn the exit node off, if the kill switch is certainly off. This account's traffic then goes out directly
managed-can-settings = see this account's settings for DNS, subnets and the local network, and what this computer offers to the tailnet
managed-can-settings-accept-dns = turn the tailnet's DNS on and off
managed-can-settings-accept-routes = turn the subnets of other devices on and off
managed-can-settings-exit-node-lan-access-off = turn off access to the local network beside the exit node
managed-can-settings-advertise-exit-node-off = stop offering this computer as an exit node
managed-can-settings-advertise-routes-off = stop offering subnets
managed-can-settings-full-control-off = turn full control off
managed-can-settings-advertise-exit-node = offer this computer as an exit node, so that others can use its internet connection
managed-can-settings-advertise-routes = offer any subnets, so that others can reach devices in the networks of this computer
managed-can-action-reconnect-relays = reconnect to the relays
managed-can-confirm = confirm its own changes
managed-changes-undone = Changes that could cut the device off, or that open something, are undone after 60 seconds unless the same device confirms them. What you change here yourself is never undone. With the kill switch, a device can choose another exit node but never turn it off, change the tailnet's DNS or turn on subnets. While the background program does not run, nothing is undone.
managed-rights-paired = This is also for devices that are already paired.

# What they may do
managed-access = What paired devices may do
managed-more = This version can do more
managed-more-line = Paired devices cannot do it yet
managed-more-hint = An update never allows paired devices more by itself. You can look at what is new and allow it.
managed-more-button = Look…
managed-agree-question = Allow paired devices of “{ $name }” more?
managed-agree-yes = Allow
managed-guests = Guests can choose the exit node
managed-guests-hint = Guests are devices of other people and devices with tags. If you turn this off, an open change of a guest is undone.
managed-guests-question = Let guests choose the exit node of “{ $name }”?
managed-guests-opens = A guest can then send this account's traffic through any exit node that the account can use, also through the guest's own device. That device sees where the traffic goes, and can read and change what is not encrypted. This also works with the kill switch on.
managed-guests-yes = Let guests choose
managed-full = Full control for owners
managed-full-hint = Owners can also offer this computer as an exit node, and its networks. It can only be turned on here. A paired owner can turn it off. Then an open change that needed it is undone.
managed-full-question = Give owners full control of “{ $name }”?
managed-full-opens = An owner's device can then let others use this computer's internet connection with its address, and reach devices in its local networks. It works once the tailnet approves it, which can also happen automatically. A stolen phone could do this too. Guests get nothing more.
managed-full-yes = Give full control

# An open change
managed-change = A change from a device
managed-change-open = Not confirmed yet
managed-change-hint = It is undone unless the same device confirms it in time. You can decide now instead. If you change the same setting yourself, that stays. If the old value could be less safe by now, it is not undone by itself, and you decide.
managed-change-left = Undone in { $seconds } s
managed-change-undoing = Being undone
managed-change-waits = Waits until the account runs and is connected
managed-change-again = It is tried again
managed-change-failed = It could not be undone
managed-change-failed-hint = So it stays as it is for now. You can keep it, or change the setting yourself.
managed-change-undo = Undo now
managed-change-keep = Keep
managed-change-lost = The record of a change is not right
managed-change-lost-hint = A device's change may not be undone, or may be undone although it is over. Check the exit node and the other settings. Devices can change nothing until you have.
managed-change-checked = I have checked
managed-key-exit-node = exit node
managed-key-accept-dns = the tailnet's DNS
managed-key-accept-routes = subnets of other devices
managed-key-exit-node-lan-access = local network beside the exit node
managed-key-advertise-exit-node = offered as an exit node
managed-key-advertise-routes = offered subnets
managed-key-full-control = full control
managed-action-reconnect-relays = reconnect to the relays
managed-value-none = none
managed-none-exit = no exit node
managed-value-on = on
managed-value-off = off
managed-value-auto = chosen automatically

# Pairing
managed-pair = Pair a device
managed-pair-hint = Shows a code for TailSocks on the other device. Open this computer there, and enter or scan the code.
managed-pair-button = Show a code…
managed-pair-not-open = It must be open first
managed-code-question = Show a pairing code for “{ $name }”?
managed-code-who = For 10 minutes, every device that the tailnet's rules allow can try to enter the code. After 5 wrong codes in total it ends. The first device with the right code is paired.
managed-code-class = So show it to nobody else. An owner stays paired until you remove it, and a guest for 24 hours. The code ends when you leave this page.
managed-code-yes = Show the code
managed-code-enter = Enter or scan it in TailSocks on the other device
managed-code-left = Ends in { $time }
managed-code-wrong = { $name } has entered a wrong code. Left: { $count }
managed-code-hide = End the code
managed-code-no-qr = The name of this computer is too long for a QR code. Enter the digits.
managed-last-code = The last code
managed-ended-paired = Paired: { $name } ({ $class })
managed-ended-locked = Ended after too many wrong codes, the last from { $name }
managed-ended-expired = Its time is over
managed-ended-other = It has ended, and it is not known why

# Devices
managed-devices = Paired devices
managed-paired = Pairings
managed-none = No device is paired
managed-until-removed = until you remove it
managed-left = for { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
}
managed-paired-at = Paired: { $ago }
managed-used-at = Last request: { $ago }
managed-remove = Remove

# What has happened
managed-seen = I have seen this
managed-journal = Journal
managed-journal-all = Show everything
managed-event-paired = paired
managed-event-pair-failed = wrong code
managed-event-pair-locked = too many wrong codes, the code has ended
managed-event-unpaired = has ended its pairing
managed-event-revoked = removed here
managed-event-revoked-all = all pairings were deleted here
managed-event-expired = its time was over
managed-event-reset = the pairings were deleted
managed-event-identify = asks to be shown here
managed-event-denied = refused
managed-event-exit-node = has chosen
managed-event-setting = has changed
managed-event-action = has done this
managed-event-unsure = this may not have worked
managed-event-confirmed = has confirmed its change
managed-event-kept = its change was kept here
managed-event-taken = its change is not undone, as it was changed here
managed-event-gone = its change is gone together with the login
managed-event-reverted = its change was undone
managed-event-not-reverted = its change could not be undone
managed-why-not-confirmed = not confirmed
managed-why-restarted = the background program was restarted
managed-why-turned-off = this was turned off, or the login has changed
managed-why-pairing-ended = its pairing has ended
managed-why-right-ended = it may not do this any more
managed-why-undone-here = undone here
managed-why-other-value = another value was set than the device asked for
managed-why-op-not-agreed = you have not allowed this yet
managed-why-op-guest-exit-off = guests may not choose the exit node
managed-why-op-old-version = its TailSocks cannot confirm changes
managed-why-op-needs-full = full control is off
managed-why-setting-unknown = not a setting that devices can change
managed-why-setting-only-at-device = this is only possible here
managed-why-action-unknown = a computer does not do this for devices
managed-why-kill-switch = the kill switch is on, or it is not known
managed-why-wrong-token = wrong key
managed-why-user-changed = it belongs to somebody else now
managed-why-class-lost = it is not an owner's device any more
managed-why-op-never = this is never possible
managed-why-op-not-allowed = it may not do this
managed-why-unreadable = the file was damaged
managed-why-not-writable = the file cannot be written
managed-why-missing = the file is gone, so managing is off
managed-why-another-node = this computer has signed in as another device
managed-why-logged-out = the account was signed out

# End all
managed-end = End all remote management
managed-end-hint = For all accounts: turns it off, ends all connections, and deletes the codes and the pairings. This also works if it cannot be saved, but then the error says so.
managed-end-button = End all…
managed-end-question = End all remote management?
managed-end-all = It is turned off for all accounts at once. The codes and the pairings of all accounts are deleted.
managed-end-again = To manage this computer again, you have to turn it on and pair each device anew.
managed-end-yes = End all

# In "What is reachable"
managed-fact = Managing this computer
managed-fact-hint = Devices that the tailnet's rules allow can reach port 28115 while this is on. Only paired devices can do something, and only what its page says.

managed-port = Close port 28115 while management is on
managed-port-hint = When off, normal tailnet access rules apply to this port. Another user on this computer could receive a paired device’s token if management stops.

# Owner rights for a guest for a while (F115)
managed-can-elevate-request = ask for the rights of an owner for a while. You decide, and the system confirms it is you
managed-elevate = Requests for the rights of an owner
managed-elevate-for = asks for owner rights for { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
}
managed-elevate-until-pairing = asks for owner rights until its pairing ends (24 hours at most)
managed-elevate-hint = While they last, this device can do what an owner can do, and no more than you have allowed owners to do. The system asks you to confirm: Touch ID, Windows Hello or the password of this computer. They end by themselves when the time is over, when you end them, when its pairing ends, and when TailSocks restarts.
managed-elevate-allow = Allow…
managed-elevate-refuse = Refuse
managed-elevated = Owner rights for a while
managed-elevated-left = { $count } { $unit ->
    [minutes] min
    [hours] h
   *[days] d
} left
managed-elevated-end = End now
managed-event-elevate-asked = asks for owner rights
managed-event-elevated = has owner rights
managed-event-elevate-refused = request for owner rights refused
managed-event-elevate-ended = owner rights ended
managed-why-time = its time is over
managed-why-user = you decided
managed-why-pairing = its pairing has ended
managed-why-off = managing was turned off
managed-why-cancelled = the confirmation was cancelled
managed-why-failed = the system did not confirm you
managed-reason-protected = The kill switch is on or unknown; undo could open a way around the exit node.
managed-reason-exit_changed = The exit node may have changed; the old value could bypass its protection. Keep the change or choose the setting yourself.
managed-reason-around_changed = The local network, subnets or DNS may have changed since the old exit node was used. Keep the change or choose the exit node yourself.
managed-reason-protection_changed = The kill switch settings may have changed; the old value might be less protected. Keep the change or choose the setting yourself.
managed-reason-incoming = The previous offer may have been blocked from incoming connections, but would now be reachable. Keep the change or choose what to offer yourself.
managed-reason-connector = It is unclear whether this computer is the same app connector as before. Check the offered addresses, then keep the change.
managed-reason-still_offered = Addresses added by the device are still offered. Check them, then keep the change.
managed-reason-not_asked = The setting is neither the old value nor the requested value, and its author is unknown. Check it, then keep the change.
managed-reason-other_id = This may no longer be the same signed-in device. Keep the change or choose the setting yourself.
managed-reason-not_known = The device identity is not known yet. The change will be undone when the account connects.
managed-reason-other_profile = A different profile is in use. The change will be undone when the old profile is used again.
managed-reason-gone = The login is gone; there was nothing to undo.
managed-reason-unchecked = An undo was being written, but what it changed and for which login cannot be checked. Check the setting.
managed-reason-whose = The old value is set, but it is unknown who set it. Nothing was changed.
managed-reason-whose_ip = The old exit node was chosen by IP; it is uncertain whether the current ID is the same. Check it.
managed-reason-keep_unknown = The current value cannot be checked after an undo was being written. To end this anyway, choose Keep again.
managed-reason-keep_value = The current value is not the device’s requested value. Check the value below and choose Keep again to keep it.
