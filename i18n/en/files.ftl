# Messages start with "files-".
files-title = Files
files-window = Open a window of its own for sending
files-window-short = Own window
files-window-title = Send files
files-window-close = Sending goes on without this window
files-window-close-info = You can close this window: sending goes on. You can watch it on the “Files” page of TailSocks. If TailSocks has no other window, it stays in the tray, or closes if it has no icon there. That does not stop the sending.
files-window-asking = Handing over the files…
files-window-asking-info = The background program of TailSocks is taking the files. This window closes as soon as it has answered. If it refuses them, you will see why here.
files-window-close-now = Close without waiting
files-window-main = Open TailSocks
files-window-no-account = There is no account yet. Add one in TailSocks first.
files-window-notices = Messages in TailSocks that you have not seen: { $count }
files-no-window = This system could not open a window of its own for sending, so choose the device here.
files-last-known = Last known:
files-too-many = There are too many files to hand over at once: { $count }. Choose them in this window.
files-drop = Drop the files to choose where to send them
files-old = The background program is too old
files-no-taildrop = It cannot send or receive files. Replace it at the top of this window or in the settings.
files-tab-send = Send
files-tab-received = Received
files-tab-history = History

# Sending
files-send-title = Send files
files-choose = Choose files…
files-choose-hint = { $os ->
        [linux] Or drag files onto this window, if your desktop allows it. Nothing is sent until you click “Send”.
       *[other] Or drag files onto this window. Nothing is sent until you click “Send”.
    }
files-no-dialog = The system’s file dialog did not open. On Linux it needs xdg-desktop-portal or zenity. You can also drag files here, or use this command: tailsocks send
files-remove = Remove
files-remove-all = Remove all
files-chosen = Chosen: { $count }, { $size }
files-more = And { $count } more
files-is-folder = Folders cannot be sent. Make an archive and send that.
files-missing = There is no such file.
files-not-regular = This is not a regular file.
files-unreadable = It cannot be read.
files-device = To which device?
files-no-files = Choose files.
files-no-device = Choose a device.
files-bad-files = Remove the files that cannot be sent.
files-device-gone = The chosen device is no longer in the list.
files-outdated = There is no connection to the background program of TailSocks.
files-offline = offline
files-other-user = another user’s device, not allowed by the network’s rules
files-not-allowed = Taildrop is off in this network
files-no-taildrop-there = no Taildrop on this device
files-not-ready = this account is not connected
files-send = Send
files-send-to = Send to { $name }

# What is or was sent
files-sends-title = Sent files
files-to = to { $name }
files-queued = waiting
files-sending = sending
files-finishing = the device is saving it
files-busy = the device is busy
files-busy-info = The device is still busy with an earlier transfer of a file with this name. TailSocks tries again.
files-error-busy = The device refused it: an earlier transfer is open
files-error-busy-info = The device still keeps an earlier transfer of a file with this name open, so it refused this one. It may do so for hours. Send the file under another name, or restart Tailscale or TailSocks on that device and try again.
files-error-maybe-there = It may be there already. Look on the device first.
files-error-maybe-there-info = The device still keeps an earlier transfer of a file with this name open, and may already have that whole file. So this one is not tried again automatically. Look on the device first.
files-done = sent
files-failed = not sent
files-canceled = canceled
files-unknown = unknown state
files-cancel = Cancel
files-retry = Try again
files-progress = { $done } of { $size }
files-speed = { $speed }/s

# Receiving
files-problem-line = A problem with received files: { $reason }
files-folder = Folder
files-folder-other = Another folder
files-folder-default = Default folder
files-folder-unknown = not known
files-folder-change = Change…
files-folder-own = Use the default
files-folder-open = Open folder
files-waiting = { $count ->
        [one] { $count } file is received, but is not in the folder yet. It is safe, and TailSocks will try again.
       *[other] { $count } files are received, but are not in the folder yet. They are safe, and TailSocks will try again.
    }
files-problem = There is a problem with received files. Those that have already come are safe.
files-from = from { $name }
files-stalled = nothing arrives
files-none = No files have been received yet
files-not-received = not received
files-saved-as = saved as { $name }
files-open = Open
files-show = Show in folder
files-moved = The file is no longer there: { $path }
files-no-folder-yet = The folder is not there. The default folder is made when the first file comes.

# Sizes and times
files-size-b = { $n } B
files-size-kb = { $n } kB
files-size-mb = { $n } MB
files-size-gb = { $n } GB
files-ago-now = just now
files-ago-minutes = { $n } min ago
files-ago-hours = { $n } h ago
files-ago-days = { $n ->
        [one] { $n } day ago
       *[other] { $n } days ago
    }
files-settings-taildrop = Taildrop settings
files-settings-drive = Taildrive settings
