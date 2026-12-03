# Messages start with "cache-".
cache-title = Start without the server
cache-use = Start from the saved network map
cache-use-hint = tailscaled can keep the last map of the network on this computer. After a start it then connects to your devices before the control server answers, even if the server is blocked or slow. Until it answers, new and removed devices and changed rules are not known. The server decides for each device whether it may keep a map. Headscale may not support this.
cache-old-hint = If you turn this off, tailscaled uses and saves no map, and TailSocks asks it to delete the old one after each start. It does not say whether that worked, or how large the map is.
cache-allowed = The server allows it
cache-refused = The server does not allow it
cache-offline = No server: it uses the map it has
cache-unknown = Connect to see if the server allows it
cache-not-deleted = The old map may still be there
cache-clear = Delete the saved network map
cache-clear-hint = This is only about this account, and tailscaled has to run. If the setting above is on and the server allows it, the next map is saved again.
cache-clear-button = Delete
cache-asked = tailscaled was asked to delete it
