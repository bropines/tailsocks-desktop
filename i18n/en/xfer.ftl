# Messages start with "xfer-". They are about transferring files: typed paths, several downloads and their folder, the file manager, and notifications.

# A typed path
xfer-path = Path in this shared folder
xfer-path-go = Go
xfer-path-info =
    It begins at the shared folder that is open, with “/” between the names, like 2026/photos. Empty opens the shared folder itself.
    It cannot lead to another device, another shared folder or this computer.
xfer-path-local = This is a path of this computer, not of the shared folder.
xfer-path-url = This is an address. Type only the names of folders.
xfer-path-up = The path cannot lead up. Type it from the shared folder, without “.” and “..”.
xfer-path-name = A name in the path cannot be used.

# Several downloads
xfer-choose = Select several
xfer-choose-one = Select: { $name }
xfer-choose-page = Select this page
xfer-choose-info =
    Nothing is downloaded until you click “Download selected”. The selection stays on all pages of this folder.
    Folders are counted first, and then TailSocks asks you. Files alone begin at once.
xfer-download-chosen = Download selected: { $count }
xfer-chosen = Download what is selected
xfer-chosen-files = Files that were selected: { $count }
xfer-chosen-without = Folders that cannot be downloaded: { $count }
xfer-chosen-new = Each folder goes into a new folder. Nothing is replaced. If one of them fails, the others go on.
xfer-not-begun = Not added to the downloads: { $count }
xfer-at-once = Downloads at once
xfer-at-once-info = Each file that you download on its own counts as one, and so does a whole folder: its files are downloaded one after another. With a smaller number, downloads that already run go on.

# Where they are saved
xfer-folder-kept = TailSocks remembers this folder for this account.
xfer-folder-old = The background program is too old to remember this folder, so it is forgotten when the window is closed.
xfer-folder-refused = Nothing was downloaded: files cannot be saved in this folder
xfer-folder-choose = Choose a folder and download…

# Notifications. The lock screen shows them, so they have only numbers.
xfer-sent-done = Files sent: { $count }.
xfer-sent-failed = Files not sent: { $count }.
xfer-sent-unsure = Files that may have arrived, which is not known: { $count }.
xfer-loaded-done = Downloads finished: { $count }.
xfer-loaded-failed = Downloads failed: { $count }.
xfer-loaded-unsure = Downloads that left something out: { $count }.

# The template for Taildrive in the admin console
xfer-policy = Template for the rules…
xfer-policy-info = The button opens the template “Taildrive between a person’s own devices” in the admin console. It changes nothing by itself: there you see what it adds, check it, and save it like any other change of the policy.
xfer-policy-server = The admin console has a template for Taildrive, but only for networks on Tailscale’s own server.
xfer-policy-hidden = The admin console has a template for these rules. To see it, turn on “{ $switch }” in Settings → { $category }.
xfer-policy-none = No profile can change the rules of the network of “{ $name }”
xfer-policy-how = It needs a profile for Tailscale with its token or client secret. Turn on “allow changes” for it. Add it here or change one, and then choose it in this message.
xfer-policy-which = Which profile belongs to the network of “{ $name }”?
xfer-policy-check = Check that the profile “{ $profile }” belongs to the network of “{ $name }”. Nothing has changed yet.
xfer-policy-missing = This version of the background program has no Taildrive template

# The WebDAV proxy in the file manager
xfer-dav = Open in the file manager
xfer-dav-open = Connect…
xfer-dav-info = Finder or the file manager of your desktop opens the address above. The system shows the shared folders as a server until you disconnect it there.
xfer-dav-password = The system asks for a user name and a password. Enter the name above, and paste the password after you have copied it here. TailSocks does not give the password to any program. The system may offer to save it.
xfer-dav-asked = Answer the question of the system
xfer-dav-closed = Open the proxy above first
xfer-dav-address = Its address is not one of this computer
xfer-dav-windows = Explorer does not send a password to such an address
xfer-dav-no-webdav = The file manager has no WebDAV: gvfs-backends or gvfs is missing
xfer-dav-unknown = The file manager of this desktop is not known. Use the address above.
