# Messages start with "drive-".
drive-title = Shared folders
drive-line = What other devices share (Taildrive)
drive-tab-folders = Folders
drive-tab-downloads = Downloads
drive-none-here = The shared folders of this account are not known

# Folders
drive-devices = Devices
drive-unknown = It is not known what is here
drive-asking = Asking…
drive-refresh = Refresh
drive-up = Up
drive-open = Open
drive-download = Download
drive-first = First page
drive-next = Next page
drive-no-more = There is nothing after this
drive-skipped = Not shown, because their names cannot be used: { $count }
drive-empty = This folder is empty
drive-no-devices = No device shares folders with you now
drive-no-devices-help = Devices that are offline are not listed here.
drive-no-shares = This device shares no folders with you

# Why a folder or a file could not be had. The end is the layer's code.
drive-no-shares-help = Its owner may share none, or the network’s rules do not let you see them.
drive-problem-other = This did not work
drive-problem-not_connected = This account is not connected
drive-problem-not_allowed = The network does not allow Taildrive on this device
drive-help-not_allowed = Ask its administrator to allow it in the access rules.
drive-problem-denied = The network’s rules do not let you in here
drive-help-denied = Ask its administrator for access to this folder.
drive-problem-not_found = It is no longer there
drive-help-not_found = It may have been moved, or is no longer shared with you.
drive-problem-offline = The device is offline
drive-help-offline = Turn it on, connect it, and try again.
drive-problem-unreachable = The device does not give out its files
drive-help-unreachable = On Windows and macOS its Tailscale app must be open. A phone may be asleep.
drive-problem-timeout = No answer came in time
drive-help-timeout = The device may be asleep, or have a slow connection.
drive-problem-too_large = There is too much in this folder to show it
drive-problem-broken = The connection ended too early
drive-help-broken = Check that the account and the device are connected, and try again.
drive-problem-not_folder = This is a file, not a folder
drive-help-not_folder = Open the folder it is in, and download it there.
drive-problem-exists = Something with this name is already here
drive-help-exists = Choose another name.
drive-own-server = Your own server, such as Headscale, may not have Taildrive.
drive-rules-info =
    Taildrive needs the permission of the network’s access rules. Only its administrator can change them.
    This device needs the attribute drive:access, and the one that shares needs drive:share.
    There must also be a grant with tailscale.com/cap/drive from this device to the one that shares. It says which folders you can see, and whether you could change them.

# Downloads
drive-save-to = Save to
drive-save-info =
    Until you choose another folder, this is the account’s Taildrop folder.
    Files that are already there are never replaced. On Windows and macOS, downloaded files are marked as files from the internet.
    If a download is interrupted, it begins from the start. It stops when the account is stopped, disconnected or logged out.
drive-taildrop-folder = Taildrop folder
drive-use = Use
drive-no-downloads = Nothing was downloaded yet
drive-queued = waiting
drive-loading = downloading
drive-done = downloaded
drive-failed = not downloaded
drive-canceled = canceled

# A whole folder
drive-whole = This whole folder
drive-whole-count = Download…
drive-whole-yes = Download folder
drive-whole-info =
    TailSocks first counts what is in the folder, and then asks you. If there is more by the time it begins, nothing is downloaded.
    It all goes into a new folder, and nothing is replaced. What was saved stays, also if you cancel.
    Links look like ordinary files and folders, because the other device follows them. If one leads back to a folder above it, a limit is exceeded and the folder is not downloaded.
drive-whole-counting = Counting what is in the folder…
drive-whole-found = Files: { $files }, folders: { $folders }, { $size } together
drive-whole-skipped = Not downloaded, because the name cannot be used or the size is not known: { $count }
drive-whole-unlisted = Folders that cannot be read and will be empty: { $count }
drive-whole-to = Save to: { $folder }
drive-whole-new = It all goes into a new folder. Nothing is replaced.
drive-whole-limits = At once at most { $entries } files and folders, { $depth } folders deep, { $size } together
drive-whole-over = This folder has more than can be downloaded at once. Open it, and download the folders in it one by one.
drive-whole-nothing = Nothing was saved
drive-whole-saved = Saved: files { $files } of { $all-files }, folders { $folders } of { $all-folders }
drive-whole-left-out = Left out (cannot be used, or changed): { $count }
drive-whole-failed = Files that could not be downloaded: { $count }
drive-whole-unread = Empty folders that could not be read: { $count }

# For other programs
drive-tab-proxy = Other programs
drive-proxy = WebDAV for other programs
drive-proxy-hint = Other programs on this computer can open the shared folders, for example a file manager or a player. They need the address, the user name and the password below.
drive-proxy-only = The proxy only leads to this account’s shared folders. It listens on 127.0.0.1 and has its own port. No tailnet can reach that port, and no setting opens it.
drive-proxy-closed = It works while the account is connected and TailSocks is running in the background, even if its window is closed. There is none for TUN.
drive-proxy-read-only = Read only
drive-proxy-read-only-hint = Programs can then only open and download files. The network’s rules can also forbid changes.
drive-proxy-again = It could not be opened
drive-proxy-unknown = Its state is not known
drive-proxy-off = Closed
drive-proxy-starting = Waiting until no tailnet can reach its port
drive-proxy-waits = Open, but the account is not connected
drive-proxy-open = Open, with changes
drive-proxy-open-read = Open, read only
drive-proxy-working = Saving…

drive-proxy-ask-open = Open the shared folders to other programs?
drive-proxy-yes-open = Open
drive-proxy-ask-write = Let other programs change files?
drive-proxy-yes-write = Allow changes
drive-proxy-can-write = Programs on this computer will be able to read, change and delete files on other devices, as if you did it from this device. TailSocks will not ask each time.
drive-proxy-can-read = Programs on this computer will be able to only read files on other devices, as this device. They cannot change anything.
drive-proxy-who = Every program that knows the password can do this, also one of another user of this computer. The proxy listens only on 127.0.0.1, so other computers cannot connect to it.
drive-proxy-rules = The network’s rules say which folders can be opened and changed. Only turn this on if you trust the programs you give the password to.
drive-proxy-store = TailSocks makes a random password and keeps it in a file that only you can read. A program may store the password too.

drive-proxy-address = Address
drive-proxy-programs = The address leads to your network, then to the devices and their shared folders. Files you open through it may not be marked as files from the internet, so check them before you run them.
drive-proxy-mac = macOS: in Finder choose Go → Connect to Server, and enter this address.
drive-proxy-linux = Linux: in the file manager use this address with dav:// instead of http:// (in KDE webdav://).
drive-proxy-windows = Windows: Explorer does not send a password to such an address, and changing that for the whole computer is not safe. Use a program that can, such as WinSCP or rclone. Or use "Disk" below, with WinFsp.
drive-proxy-user = User name
drive-proxy-password = Password
drive-proxy-copy = Copy
drive-proxy-new-password = New password
drive-proxy-new-port = New port
drive-proxy-replace = Replace…
drive-proxy-ask-password = Replace the password?
drive-proxy-ask-port = Replace the port?
drive-proxy-yes-new = Replace
drive-proxy-new-password-text = The old password stops working at once. Enter the new one in your programs.
drive-proxy-new-port-text = The address changes. Enter the new one in your programs. The old port stays closed to the tailnets until it is certain that nothing of TailSocks uses it.
drive-proxy-breaks = Connections of other programs are cut, and a file that is being copied may stay incomplete.

drive-guard = WebDAV for other programs
drive-guard-redirects = Block redirects from devices
drive-guard-redirects-hint = If a device tries to send a program to another address, the program gets an error instead. TailSocks itself never follows such a redirect.
drive-guard-redirects-off = Off: a device can send programs to other addresses
drive-guard-redirects-ask = Allow redirects from devices?
drive-guard-redirects-risk = A changed device can send a program to another device or an outside site, around the exit node and the kill switch. A careless program may also send its WebDAV password there.
drive-guard-pages = Protect pages opened in a browser
drive-guard-pages-hint = Pages from shared folders cannot run scripts or load other files. This uses the same rules as Tailscale. Other programs ignore them.
drive-guard-pages-off = Off: only the device’s own rules for pages apply
drive-guard-pages-ask = Stop protecting pages?
drive-guard-pages-risk = If the browser knows the WebDAV password, a page opened from one shared folder can read or change files in the others.
drive-guard-yes = Turn off
