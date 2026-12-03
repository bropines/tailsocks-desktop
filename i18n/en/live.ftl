# Messages start with "live-".
live-title = Live state
live-line = What an account does right now
live-hint = New every few seconds while this page is open
live-about = “Setup” says whether the proxies of the account listen on their ports, and the log has its errors. The report has the same numbers, without the name of the relay.

live-runs = Wanted and real
live-on = Runs, as you want
live-starting = Is starting, as you want
live-not-on = You want it to run, but it does not
live-off = Is off, as you want
live-not-off = You turned it off, but that is not certain

live-state = State of tailscaled
live-no-process = It does not run
live-no-warnings = None

live-relay = Own relay
live-relay-hint = Other devices reach this one through this relay until there is a direct way. If tailscaled has no connection to it, there is a warning.
live-no-relay = None chosen
live-not-connected = Not connected

live-ways = Ways to devices
live-direct = directly: { $count }
live-relayed = through a relay: { $count }
live-peer-relay = through another device: { $count }
live-way-unknown = way not known: { $count }
live-quiet = Nothing was sent lately

live-traffic = Traffic
live-traffic-hint = Between this account's tailscaled and the devices that it knows now. The numbers can get smaller, for example after it has started again.
live-bytes = received { $rx }, sent { $tx }
