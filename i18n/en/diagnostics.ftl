# Messages start with "diag-".
diag-title = Diagnostics
diag-tab-state = State
diag-tab-logs = Log
diag-tab-report = Report
diag-close = Close
diag-no-service = No connection to the background program
diag-needs-service = This needs the background program of TailSocks, and there is no connection to it.
diag-old-service = The running background program of TailSocks may be older than this window and not know this yet. Then replace it: the button is at the top of this window, or in the settings under “About TailSocks”.

diag-warnings = Warnings
diag-warnings-none = Tailscale reports no problems
diag-warnings-unknown = No account is running
diag-health-last-known = The last known warnings
diag-since-now = For less than a minute
diag-since-minutes = For { $count ->
        [one] { $count } minute
       *[other] { $count } minutes
    }
diag-since-hours = For { $count ->
        [one] { $count } hour
       *[other] { $count } hours
    }
diag-since-days = For { $count ->
        [one] { $count } day
       *[other] { $count } days
    }

diag-checks = Setup
diag-checks-hint = The checks only look. They change nothing and send nothing.
diag-checks-again = Check again
diag-checks-fine = No problems
diag-checks-fine-count = Fine: { $count }
diag-checks-problems = Problems: { $count }
diag-checks-unknown = Not known: { $count }

diag-report = Report
diag-report-line = You see it before you copy it
diag-report-hint = Versions, states, settings (only yes, no and counts), checks and the last lines of the logs, without private data. You see all of it before you copy it. TailSocks sends it nowhere.
diag-report-make = Create a report
diag-report-read = TailSocks cannot recognise all private data. Please read the report before you share it.
diag-report-copy = Copy

diag-log-service = Background program
diag-log-search = Search
diag-log-pause = Pause
diag-log-continue = Continue
diag-log-about = Copying and saving
diag-log-hide = Hide private data
diag-log-hide-hint = Private data is hidden here, in the search, and in what you copy and save. This hides node keys, login links, email addresses, names of tailnets, of this computer and of its user, and public IP addresses. Local ones, such as 100.64.0.0/10, stay. Other private data may stay too. Keys for logging in and passwords are always hidden.
diag-log-not-hidden = Private data is shown here, and copies and files will have it.
diag-log-copy = Copy selected
diag-log-copy-all = Copy shown
diag-log-copy-hint = Click a line to select it. Shift and a click select all shown lines up to it. Without a selection, all shown lines are copied. Saving takes the whole log.
diag-log-save = Save…
diag-log-older = Load older lines
diag-log-many = Only the newest lines stay on this page if there are very many. All of them stay in the file.
diag-log-gap = Some lines are missing: they were removed before they could be read.
diag-log-old = There may be newer lines: no connection to the background program.
diag-log-loading = Loading the log…
diag-log-no-layer = No connection to the background program
diag-log-no-layer-line = It reads the log. The lines appear when it answers.
diag-log-failed = The log cannot be read
diag-log-again = TailSocks tries again every few seconds.
diag-log-empty = This log is empty
diag-log-empty-line = New lines appear here by themselves.
diag-log-filtered = The filter hides all lines
diag-log-loaded = Loaded lines: { $count }
diag-log-reset = Reset
diag-level-all = All lines
diag-level-warnings = Warnings and errors
diag-level-errors = Errors
diag-level-hint = Levels are guessed from the words. Lines without a known level are always shown.
diag-save-path = Save the whole log to this file (full path):
diag-save-replace = Replace the file that is already there
diag-save = Save
diag-saved = Saved: { $path }

# The warnings of tailscaled, as on Android.
diag-health-no-derp-connection = No connection to relays
diag-health-no-derp-home = No connection to relays
diag-health-derp-timed-out = Relay not responding
diag-health-derp-region-error = Relay region unavailable
diag-health-not-in-map-poll = Coordination server unreachable
diag-health-mapresponse-timeout = Coordination server not responding
diag-health-tls-connection-failed = Secure connection failed
diag-health-network-status = No network
diag-health-no-udp4-bind = UDP unavailable
diag-health-magicsock-receive-func-error = Network error
diag-health-login-state = Sign-in needed
diag-health-tailsocks-login-unconfirmed = The login server has not confirmed the login
diag-health-dns-forward-failing = Tailscale DNS not answering
diag-health-local-log-config-error = The network requires logs
diag-health-local-log-config-error-text = This network requires its devices to upload logs. TailSocks never does that, so its tailscaled disconnects. The network's admin can turn network flow logs off.
diag-health-tailsocks-exit-guard = Kill switch is blocking traffic
diag-health-tailsocks-exit-guard-text = There is no route through the selected exit node, so TailSocks is blocking traffic that would go around it. If you see this while connecting, wait a little. If it stays, choose another exit node or turn it off. Without an exit node, websites will see this device's address.
diag-health-tailsocks-exit-guard-dns = DNS requests are going directly
diag-health-tailsocks-exit-guard-dns-text = DNS didn't work through the exit node, so TailSocks asked from this device, as you allowed. The DNS server can see site names and this device's address. Connections to sites still won't go around the exit node.

# The checks. A Go test compares these with go/internal/doctor/findings.go.
diag-check-check-not-finished = This check did not finish in time.
diag-check-check-not-finished-advice = Try again. A disk or a network folder may not answer.
diag-check-check-failed = This check failed: { $reason }
diag-check-layer-ok = The background program of TailSocks has the same version number as this program ({ $version }).
diag-check-layer-old = The running background program of TailSocks ({ $version }) is older than this program ({ $client }).
diag-check-layer-old-advice = Click “Replace” at the top of the TailSocks window. A running account restarts once if tailscaled or its start settings have changed, and its connections break for a moment.
diag-check-layer-new = This program ({ $client }) is older than the running background program of TailSocks ({ $version }).
diag-check-layer-new-advice = Start the new version of this program.
diag-check-layer-unknown = The versions cannot be compared. Background program: { $version }, this program: { $client }
diag-check-tailscaled-ok = The tailscaled of TailSocks is there ({ $version }).
diag-check-tailscaled-missing = tailscaled is missing: { $path }
diag-check-tailscaled-missing-advice = Install TailSocks again.
diag-check-tailscaled-other = The tailscaled next to TailSocks is not made for it ({ $version }). It does not know the kill switch.
diag-check-tailscaled-other-advice = Install TailSocks again.
diag-check-tailscaled-version = tailscaled has the version { $version }, but TailSocks needs { $wanted }.
diag-check-tailscaled-version-advice = Install TailSocks again.
diag-check-tailscaled-unknown = The version of tailscaled is not known: { $reason }
diag-check-daemon-ok = The running tailscaled has the right version ({ $version }).
diag-check-daemon-other = The running tailscaled is not made for TailSocks ({ $version }). It does not know the kill switch.
diag-check-daemon-other-advice = Stop this account and start it again. This ends the connections through its proxies.
diag-check-daemon-version = The running tailscaled still has the version { $version }, not { $wanted }.
diag-check-daemon-version-advice = Stop this account and start it again. This ends the connections through its proxies.
diag-check-daemon-unknown = The version of the running tailscaled is not known: { $reason }
diag-check-rights-ok = Only you can open the data folder.
diag-check-rights-open = Not only you have rights to this: { $path }. Other users of this computer may be able to see or change something there.
diag-check-rights-open-advice = Allow only yourself to open the data folder.
diag-check-rights-owner = This belongs to another user: { $path }
diag-check-rights-owner-advice = Make yourself the owner. This happens after a start as an administrator.
diag-check-rights-unknown = It is not known who can open the data folder: { $reason }
diag-check-write-ok = The rights of the data folder allow writing.
diag-check-write-no = TailSocks may not write to { $path }
diag-check-write-no-advice = Allow yourself to write there, and check that the disk is not read-only.
diag-check-write-unknown = It is not known whether TailSocks can write to its data folder: { $reason }
diag-check-space-ok = The data folder has { $free } MB of free space.
diag-check-space-low = The data folder has only { $free } MB of free space. Without space settings and keys cannot be saved.
diag-check-space-low-advice = Free some space.
diag-check-space-unknown = The free space is not known: { $reason }
diag-check-place-ok = The data folder is on a local disk, and not in a known folder of OneDrive or iCloud Drive.
diag-check-place-network = The data folder is in a network folder ({ $name }). Settings and keys may get lost there.
diag-check-place-network-advice = Move nothing while TailSocks runs. Turn it off with its accounts first.
diag-check-place-cloud = The data folder is in { $name }. This copies the keys, and two computers must never use the same ones.
diag-check-place-cloud-advice = Move nothing while TailSocks runs. Turn it off with its accounts first.
diag-check-place-unknown = It is not known whether the data folder is on a local disk: { $reason }
diag-check-ports-unknown = It is not known which ports are in use: { $reason }
diag-check-port-ours = The account's tailscaled uses its port { $port }.
diag-check-port-free = The port { $port } is free.
diag-check-port-others-unknown = None of your programs uses the port { $port }. The system does not say whether a program of another user does.
diag-check-port-others-unknown-advice = If one does, the account says so when it starts.
diag-check-port-missing = tailscaled runs, but nothing listens on its port { $port }.
diag-check-port-missing-advice = If it has not just started, look into its log.
diag-check-port-busy = Another program uses the port { $port }: { $process }
diag-check-port-busy-advice = End that program. Until then this account may not start.
diag-check-port-busy-unknown = Another program uses the port { $port }. Its name is not known.
diag-check-port-busy-unknown-advice = It may belong to another user. Until it ends, this account may not start.
diag-check-port-user-unknown = The port { $port } is in use. It is not known whether by this account's tailscaled.
diag-check-port-account-unknown = It is not known who should use the port { $port }, because the account's tailscaled is not known: { $reason }
diag-check-tailscale-none = There is no sign of another Tailscale client.
diag-check-tailscale-installed = Another Tailscale client is installed but does not run: { $what }
diag-check-tailscale-running = Another Tailscale client runs: { $what }. Both can be used at the same time.
diag-check-tailscale-running-advice = This computer can be there twice in one network, with similar names. If the other client uses an exit node or routes to other networks, the connections of TailSocks go through them too.
diag-check-tailscale-unclear = It is not known whether this tailscaled belongs to TailSocks: { $what }. { $reason }
diag-check-tailscale-unknown = It is not known whether another Tailscale client runs: { $reason }
diag-check-netbird-running = NetBird runs: { $what }. TailSocks works next to it.
diag-check-netbird-running-advice = Both may use addresses from 100.64.0.0/10. With the kill switch, TailSocks then refuses the addresses of NetBird unless you allow its network under the kill switch in the settings.
diag-check-clock-maybe-wrong = tailscaled says that a server's certificate is not valid at this time. This computer's clock may be wrong.
diag-check-clock-maybe-wrong-advice = Check the date, the time and the time zone.
diag-check-byedpi-ok = The ByeDPI of this package is there.
diag-check-byedpi-missing = An account uses the ByeDPI of this package, but it is not there or cannot be run. The account does not start without it.
diag-check-byedpi-missing-advice = Install TailSocks again. If this package has no ByeDPI, choose its program in the settings of the account or turn ByeDPI off there.
diag-check-share-ok = Shared folders that other devices can use: { $count }. The rules of the network decide who may read or change them.
diag-check-share-shields = Folders are shared, but the account blocks incoming connections, so nobody gets to them.
diag-check-share-problem = Sharing folders is on, but none is shared: { $reason }
diag-check-share-problem-advice = The page with the shared folders says what can be done.
diag-check-share-folder = Shared folders that are gone or cannot be used: { $count }
diag-check-share-folder-advice = Bring them back, or remove them from the shared folders.
diag-check-share-new = Folders that another program has added or changed: { $count }. They are not shared.
diag-check-share-new-advice = Look at them on the page with the shared folders. Agree to them there, or remove them.
diag-check-lan-open = The proxies are open to the local network at: { $addresses }. Everybody there can connect, but needs the password, which is sent unencrypted.
diag-check-lan-closed = The proxies are closed to the local network at { $address }: { $reason }
diag-check-lan-closed-advice = If this is the network that you meant, open the address again in the settings of the proxies. On this computer they still work.
diag-check-lan-unknown = It is not known whether the proxies are open to the local network at { $address }.
diag-check-lan-problem = Access from the local network has a problem: { $reason }
diag-check-lan-problem-advice = Close it in the settings of the proxies until this is solved.
diag-check-dpi-both = ByeDPI is on in an account, and this program also changes connections to get around blocking: { $what }. Together they can break connections.
diag-check-dpi-both-advice = If the control server cannot be reached, turn off one of them.
diag-check-dpi-other = This program changes connections to get around blocking: { $what }. ByeDPI is off in all accounts, so they cannot disturb each other.
diag-check-dpi-unknown = ByeDPI is on in an account. It is not known whether another program, such as zapret or GoodbyeDPI, also changes connections: { $reason }
