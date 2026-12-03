# Messages start with "console-".
console-title = Tailscale commands in your terminal
console-line = For this account only
console-hint =
    TailSocks comes with the tailscale program that fits it. This shows a command that uses it with this account. TailSocks only copies it and never runs it.
    The command is for sh, bash, zsh and fish.
console-show = Show command…
console-asking = Asking for the paths…
console-question = Command for “{ $name }”
console-copy = Copy
console-real = The command above only shows the state. But other tailscale commands change the real settings of this account, and TailSocks asks nothing first. For example, they can log it out, turn off its exit node, or make something reachable from the tailnet or the internet.
console-around = Some commands, such as netcheck, connect to the internet themselves. They do not use the proxy, the exit node or the kill switch.
console-replace = To use another command, replace “status” at the end.
console-running = It only works while the account is running. After an update, or if TailSocks was moved, copy it again.
console-missing = The tailscale program is not next to tailscaled. Download the whole TailSocks package again.
console-windows = There is no command on Windows: while the account is not running, another user of this computer could answer instead of it and get what you send.
console-unknown = TailSocks does not know a command for this account
