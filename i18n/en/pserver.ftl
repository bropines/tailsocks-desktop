# Messages start with "pserver-". They are about what the server says about this computer's access, before and after a policy is saved.
pserver-title = What the server says about this computer
pserver-info = The whole current policy is sent as well, to compare what both allow.
pserver-info-who = If this computer is in the tailnet, its user's login and its address with the ports 22 and 443 are also sent.
pserver-info-headscale = Headscale can't say who can reach this computer. It is not asked, so this stays unknown.
pserver-not-asked = The server was not asked who can reach this computer, so this is unknown.
pserver-not = This is only the server's answer about this computer. Other devices, other incoming ports and Tailscale SSH are not checked.

pserver-before-lost = According to the server, something that is allowed now would be lost
pserver-before-unknown = It is unknown whether something would be lost
pserver-before-wider = According to the server, more would be allowed than now
pserver-before-same = The server's answers to these questions don't change
pserver-before-absent = This computer is not in this tailnet, so there was nothing to ask about

pserver-ask-user = What { $name } can reach
pserver-ask-port = Who can reach { $name }
pserver-nobody = this computer
pserver-is-lost = something is lost
pserver-is-unknown = unknown
pserver-is-wider = there is more
pserver-is-same = no difference
pserver-rewritten = The rules are written differently, but mean the same.

pserver-lost = Would be lost: { $what }
pserver-gained = Would be new: { $what }
pserver-less = Expected, but not there: { $what }
pserver-extra = Not expected, but there: { $what }
pserver-device = { $name }, ports { $ports }
pserver-device-both = { $name }, ports { $ports } (no difference for ports { $both })
pserver-wildcard = “*” for ports { $ports }. This also covers networks behind routers and the internet.
pserver-word = { $word } (TailSocks doesn't know which devices these are)
pserver-more = more entries that are not listed: { $count }

pserver-why-devices = Not all devices could be read, so it is unknown which one is this computer
pserver-why-account = It is unknown which device this account is
pserver-why-unsupported = Headscale can't answer this. Nothing was sent for it.
pserver-why-way = It is unknown how the questions would reach the server. Nothing was sent for them.
pserver-why-limit = Too many questions. This many were not asked
pserver-why-version = The server has another policy now, so it was not asked
pserver-why-changed = This computer or the way to the server has changed or is unknown, so the server was not asked
pserver-why-no-save = There is nothing to compare with: the save is not known any more, or was already checked
pserver-why-before = Some answers were unknown before the save, so there is nothing to compare them with

pserver-after-title = Check after the save
pserver-after-info = The policy was saved. This check doesn't save anything again or undo anything.
pserver-asking = Asking the server about this computer…
pserver-after-lost = According to the server, something that was expected is not allowed
pserver-after-unknown = It is unknown whether access is as expected
pserver-after-wider = According to the server, more is allowed than expected
pserver-after-same = The server's answers to these questions are as expected
pserver-after-absent = This computer is not in this tailnet, so there was nothing to ask about
pserver-outdated = Something has changed since this check, so its result no longer applies. It is unknown whether access is as expected.
