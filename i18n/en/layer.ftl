# Messages start with "layer-". For the user the layer is "the background
# program of TailSocks": "service" is what TUN has.
layer-old = The background program is older
layer-old-hint = It is still from an older build than this window, so new fixes and settings may not work yet.
layer-newer = The background program is newer
layer-newer-short = Quit this TailSocks and start the newer one
layer-unknown-title = Is the background program as new?
layer-unknown-short = It is not known whether it is
layer-unknown = If something does not work after an update, you can replace it. If it is newer than this window, that would be a step back.
layer-effects-title = Accounts may restart once
layer-effects = This only ends the running background program and starts the one that belongs to this window. A running account restarts once if tailscaled itself has changed in this build or if the account needs other settings at its start. Its connections break for a moment, and a login that is under way there must be started again. The other accounts keep running, and one that you stopped stays stopped.
layer-files = Files that are being sent or wait to be sent are stopped, and you can send them again with “Try again”. Files that are arriving continue unless their account restarts.
layer-files-now = Files are being transferred now
layer-files-short = Sending stops, and receiving may stop too
layer-place = TailSocks runs from a place that may go away
layer-builds = Running: { $old }. This window: { $new }.
layer-replacing = Replacing the background program. Accounts that need no restart keep running…
layer-failed = It was not replaced as expected
