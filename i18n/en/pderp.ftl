# Messages start with "pderp-". They are about the DERP relay regions in the access policy.
pderp-intro = DERP relays pass on traffic for devices that can't connect directly, and help them find a direct path.
pderp-cut-off = Devices that use an excluded region switch to another one. If they can't reach any other, they can lose their connection.
pderp-account = Tailscale's regions and home regions come from “{ $name }”.
pderp-account-sees = This account only sees some devices. Nothing was downloaded or measured.
pderp-tailscale = Tailscale's regions
pderp-excluded-list = Excluded in the text
pderp-own = Regions from the text
pderp-region = Region { $id }
pderp-used = Used
pderp-excluded = Excluded
pderp-last = The last known one, so it can't be excluded here
pderp-unknown = Unknown
pderp-not-listed = its name is unknown
pderp-no-servers = No servers are known for it
pderp-odd = This is something else, not a region
pderp-servers = servers: { $count }
pderp-homes = home region of visible devices: { $count }
pderp-exclude = Exclude
pderp-yes = Exclude in my text
pderp-include = Use again
pderp-show = Show the map in the text
pderp-omit = OmitDefaultRegions is on, so only the regions from the text are used, and none of Tailscale's.
pderp-none = No known region has servers. Devices that can't connect directly can't reach each other.

pderp-why-headscale = Headscale uses the regions from its own configuration, not this map. This only shows what the text says.
pderp-why-account = Tailscale's regions are unknown: they need a connected account of this computer in this tailnet. You can only use excluded regions again.
pderp-why-devices = Tailscale's regions are unknown, because this computer's devices couldn't be read. You can only use excluded regions again.
pderp-why-version = It is unknown which regions are Tailscale's. Refresh the policy. Until then, you can only use excluded regions again.

pderp-lock-spelling = The section should be spelled “derpMap”. Until then, you can only change it as text.
pderp-lock-shape = The map has an unexpected value. Until it is corrected, you can only change it as text.
pderp-lock-twice = Something is in the map twice, so it is unclear which one counts. Until then, you can only change it as text.
pderp-lock-unclear = Another section is there twice or misspelled. Correct it in the text first.

pderp-ask = Exclude { $name }?
pderp-ask-homes = This is the home region of visible devices: { $count }. They switch to another one.
pderp-ask-more = and more: { $count }
pderp-ask-own = Only regions from the text are left. If they fail, devices that can't connect directly lose each other.
pderp-ask-others = Other devices that this account doesn't see can use this region, too.
pderp-ask-text = This only changes your text. Before you save it, there is a separate question.
