# Messages start with "ptpl-". They are about the templates of the policy. Their own texts come from the layer.
ptpl-title = Templates
ptpl-intro = A template only adds to your text. Then check the changes and save them as usual.
ptpl-added = Added to your text. It is not saved yet.
ptpl-back = All templates
ptpl-missing = This version of the background program doesn't have this template
ptpl-unusable = Templates that Headscale can't use: { $count }
ptpl-partial = Headscale has only a part of this
ptpl-partial-line = Read what is missing
ptpl-required = Required
ptpl-optional = Optional
ptpl-add-value = Add
ptpl-remove = Remove
ptpl-plan = Show what it adds
ptpl-planning = Working it out…
ptpl-noted = Already in the text
ptpl-broad = This stands for too many devices: { $names }
ptpl-kept = Already there: { $count }
ptpl-existing = the text has { $value }
ptpl-add-info = This only changes your text. Nothing is sent or saved.
ptpl-add = Add to my text

ptpl-category-access = Access
ptpl-category-baseline = Basics
ptpl-category-dns = DNS
ptpl-category-exit-nodes = Exit nodes
ptpl-category-funnel = Funnel
ptpl-category-guests = Guests
ptpl-category-k8s = Kubernetes
ptpl-category-relays = Peer relays
ptpl-category-remote-management = Remote management
ptpl-category-ssh = SSH
ptpl-category-subnets = Subnets
ptpl-category-taildrive = Taildrive

ptpl-problem-missing = a value is missing
ptpl-problem-bad-value = this value doesn't fit
ptpl-problem-self-without-owner = “their own devices” needs people, and devices with tags have no owner
ptpl-problem-not-on-headscale = Headscale doesn't have this
ptpl-problem-conflict = this name has another address already
ptpl-problem-unwritable = it can't be added to this text
ptpl-problem-unreadable = First correct the text: it is not a policy now
ptpl-problem-nothing-to-add = There is nothing to add
ptpl-problem-empty = empty value
ptpl-problem-not-allowed-here = not allowed here
ptpl-problem-undefined = not in the text yet
ptpl-problem-bad-ports = wrong ports
ptpl-problem-needs-one-port = exactly one port is needed
ptpl-problem-unknown-form = unknown kind of value
ptpl-problem-unknown-autogroup = unknown autogroup, maybe a new one

ptpl-relay-cannot-relay = phones and TVs can't be relays
ptpl-relay-too-old = needs Tailscale 1.86 or newer
ptpl-relay-shared = belongs to another tailnet

ptpl-here = On this computer
ptpl-here-tailsocks-remote = For managing phones and TVs, and this computer
ptpl-here-tailsocks-remote-info = It opens TCP port 28115 of the managed devices. Remote management must be on there, and each needs a pairing. This computer can only be managed if you turn that on for the account in the settings.

ptpl-download = Download newer templates
ptpl-download-info = Only when you click: the templates come from { $url }, through this profile's own connection (its account or proxy). They are only data: nothing in them runs, and any text they make is shown to you to check before anything is saved. If the download fails, the built-in templates keep working.
ptpl-downloading = Downloading…
ptpl-download-failed = Not downloaded: { $error }
ptpl-download-when = Downloaded { $ago }, in use: { $count }
ptpl-download-done = Downloaded. New: { $added }, newer than the built-in: { $newer }
ptpl-download-not-kept = It works until the program ends, but it could not be saved: { $error }
ptpl-download-skipped = Not used: { $file }. { $reason }
ptpl-downloaded = Downloaded, version { $version }
