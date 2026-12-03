# The admin console: checks in the background
checks-title = In the background
checks-switch = Check in the background
checks-info = About every six hours, TailSocks reads the devices, users and keys of this profile. If something new waits for you, you get a notification with only the profile's name and a number. Notifications must be turned on in the settings, and the app must be running. The checks stop when the background program ends.
checks-ask = Check "{ $name }" in the background?
checks-ask-what = TailSocks will read the devices, users and keys of this profile about every six hours, without asking each time. It changes nothing.
checks-ask-stops = The checks stop if this connection, its exit node, a risk you need to agree to, any account's kill switch or the state of TUN changes, after three errors in a row, or when the background program ends. Then you have to turn them on again.
checks-yes = Turn on
checks-again = Turn on again
checks-way-direct = They only use a direct connection, like this profile. With TUN, it goes through TUN.
checks-way-proxy = They only use the proxy { $proxy }, like this profile.
checks-way-account = They only go through the account "{ $name }". If it's not connected, nothing is sent.
checks-running = Checking…
checks-next = The next one is in { $span }
checks-last = Last answer { $ago }. Found waiting: { $count }
checks-unknown = Not known: { $parts }
checks-error = Error: { $reason }

admin-stop-start = Stopped: they need your permission again
admin-stop-way = Stopped: the connection, its exit node or risks, a kill switch or TUN may have changed
admin-stop-refused = Stopped: the server refuses the token or key
admin-stop-errors = Stopped after errors
