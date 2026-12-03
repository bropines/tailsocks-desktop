# Messages start with "tray-".
tray-show = Open TailSocks
tray-tooltip = TailSocks: { $connected } of { $total } connected{ $problems ->
        [0] { "" }
       *[other] , problems: { $problems }
    }
tray-tooltip-link = TailSocks: { $state }
tray-link-version = The background program has another version
tray-link-failed = The background program does not work
tray-account = { $name }: { $state }
tray-state-off = off
tray-state-starting = starting
tray-state-waiting = not working, trying again
tray-state-failed = not working
tray-state-connected = connected
tray-state-connecting = connecting
tray-state-disconnected = disconnected
tray-state-login = you need to log in
tray-state-approval = waiting for approval by the network admin
tray-state-other = state: { $state }
tray-state-problem = { $state }, there is a problem
tray-turn-on = Turn on
tray-turn-off = Turn off
tray-connect = Connect
tray-disconnect = Disconnect
tray-login = Log in…
tray-exit = Exit node: { $name }
tray-exit-none = none
tray-exit-unknown = unavailable
tray-exit-offline = { $name } (offline)
tray-exit-all = All exit nodes…
tray-quit = Quit, accounts keep running
tray-stop-all = Stop all accounts and quit
tray-stopping = Stopping all accounts…
tray-error-account = { $name }: what you chose in the tray menu was not done.
tray-error-stop = Not all accounts could be stopped, so TailSocks did not quit.
tray-error-update = The tray icon could not be updated, so it may show an old state.
