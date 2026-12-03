# Messages start with "own-".
own-title = My shared folders
own-info = Other devices in the network can read these folders, and change them if its rules allow it. On those devices they are in Taildrive.
own-info-when = The folders are only available while TailSocks and this account run. TailSocks works in the background even when its window is closed. The files are opened with your rights on this computer.
own-none-here = This version of the background program cannot share folders
own-line-off = Nothing is shared
own-line-none = On, but no folder is shared now
own-line-on = Folders are shared
own-line-problem = Folders cannot be shared now
own-line-unknown = It is not known what may be shared, so nothing is
own-switch = Share folders
own-add-first = Add a folder first
own-impossible = Not possible now, the reason is above
own-asking = Asking…
own-not-known = The folders are not known

# Why nothing can be shared. The end is the layer's code.
own-problem = Sharing does not work
own-problem-other = Folders cannot be shared now
own-problem-not_connected = The account is not connected
own-help-not_connected = Start and connect the account. The folders are shared again after that.
own-problem-share_not_allowed = The network does not let this device share
own-help-share_not_allowed = The administrator of the network can give this device the attribute drive:share (nodeAttrs) in its access rules.
own-problem-share_root = TailSocks runs as root
own-help-share_root = It would also share files that only root may read. Start TailSocks as a normal user.
own-problem-share_core = It is not certain which tailscaled runs
own-help-share_core = Another tailscaled could try to use sudo and su. Stop the account and start it again.
own-problem-share_failed = An error, TailSocks tries again
own-problem-share_consent = What you have agreed to cannot be read
own-help-share_consent = Nothing is shared. If this does not go away, turn sharing off and start anew.
own-problem-share_running = A change may still be running
own-help-share_running = The access has ended. But something that another device had started, such as copying, moving or deleting, has not ended yet, or the server of the folders has not closed yet. Perhaps a drive does not answer. Until then nothing is shared. If it does not end, check your drives and restart the computer.
own-problem-share_unsaved = This could not be saved
own-help-share_unsaved = The access has ended, but something can be shared again when TailSocks starts the next time. Check if there is free space on the disk, and then turn sharing off.

# If what was agreed to cannot be read
own-reset = Turn off and start anew
own-reset-info = Use this if the problem does not go away by itself.
own-reset-button = Turn off…
own-reset-ask = Turn sharing off and start anew?
own-reset-ask-yes = Turn off and forget
own-reset-ask-lost = TailSocks forgets which folders you have agreed to, and which folders the names in the list are.
own-reset-ask-again = To share them again, remove each name from the list and add its folder again. The folders themselves and their files stay as they are.
own-reset-ask-file = The file that cannot be read stays too, in the data folder of this account, as drive-shares.damaged.json. An older one with this name is replaced.

own-shields = Incoming connections are blocked
own-shields-line = Nobody gets to the folders
own-shields-info = The account blocks incoming connections, so nobody gets to the folders now. They become reachable as soon as you allow such connections.

# The folders
own-folders = Folders
own-empty = Folders
own-empty-line = There are none yet
own-served = Shared
own-off = Not shared now
own-new = Not shared: added or changed by another program
own-gone = The folder is gone
own-denied = The folder cannot be read
own-ours = Never shared: it belongs to TailSocks
own-silent = The folder does not answer
own-unknown = Not known
own-agree = There are new folders
own-agree-line = Another program added or changed them
own-agree-info = TailSocks shares only folders that you have agreed to. Another program has added this one or changed where it leads. You can agree to all folders in the list, or remove those that you do not need.
own-agree-button = Look and agree…
own-again = List and access
own-again-info = If somebody changes the rules of the network or a folder, refresh the list to see it.
own-removed = This folder is no longer in the list

# A new folder
own-add = Add a folder
own-add-line = First you see who will have access
own-add-info = Choose a folder that exists. Nothing is shared before you agree. If sharing was off, the folders from before are shared again too.
own-folder = Folder
own-folder-none = No folder is chosen
own-bad-path = This folder has a name that cannot be used
own-name = Name for others
own-name-info = Others see the folder under this name. It can have Latin letters, digits, spaces, _ and parentheses. Capital letters become small ones. Rules of the network can apply to this exact name.
own-name-missing = Enter a name
own-ready = Share this folder
own-ready-line = There is a question first
own-ready-button = Continue…

# One folder
own-share = Shared folder
own-real = This is a link. The folder is here: { $path }
own-rename = New name
own-rename-info = Other rules of the network can apply to the new name. So TailSocks first shows who will have access. The old name stops working.
own-rename-button = Rename…
own-remove = Remove from the list
own-remove-line = The folder itself stays
own-remove-info = Access ends at once, also for those who are just copying a file. All shared folders are briefly disconnected.
own-remove-button = Remove
own-warning = Please check
own-warn-home = Your home folder is in it
own-warn-home-info = This is your home folder, or it is inside: with keys, passwords and settings of other programs. Anybody who may change files there can also make your programs run something.
own-warn-system = Folders of the system are affected
own-warn-system-info = This folder belongs to the system, or has a folder of the system inside.
own-warn-data = The data folder of TailSocks is in it
own-warn-data-info = The folder has the data folder of TailSocks inside, with its keys and passwords. TailSocks leaves it out, also if a link leads there, and shares everything else. It does not recognise copies of that folder in other places.
own-warn-read-only = You cannot change this folder
own-warn-read-only-info = Your rights do not let you change the folder itself, but files and folders in it may still be changed.

# Who has access
own-access = Who has access now
own-access-info = This is what the rules of the network say about the devices that are known now. The rules can change at any time, and new devices can come. Only the administrator of the network can change the rules.
own-access-unknown = It is not known who has access now: { $reason }
own-access-not-asked = It is not known who has access now
own-access-none = No known device has access now
own-access-some = Devices that can change: { $write }, only read: { $read }
own-access-part = Can change: { $write }, only read: { $read }, not checked: { $unchecked }
own-device-write = { $name }: can read, change and delete
own-device-read = { $name }: can only read
own-device-more = And more: { $count }

# The question
own-ask = Share with the network?
own-ask-yes = Share
own-ask-again = Something has changed since the last question. Please check again.
own-ask-folder = “{ $name }” is the folder { $path }
own-ask-gone = The folder is not there now. It is shared as soon as it comes back.
own-ask-denied = The folder cannot be read now: { $reason }. It is shared as soon as it can be read.
own-ask-silent = The folder does not answer now, so nothing else is known about it, such as whether your home folder is in it. It is shared as soon as it answers.
own-ask-change =Anybody who may write can also change and delete your files. There may be no way to bring them back.
own-ask-rules = Only the rules of the network decide who can read and who can write: grants with tailscale.com/cap/drive. They can change at any time, and new devices can come. Taildrive has no “read only” on this computer.
own-ask-links = Links in a folder also work if they lead out of it. Then what they lead to is shared too, but never the data folder of TailSocks.

# On the page of what is reachable
own-fact = Shared folders (Taildrive)
own-fact-hint = Devices that the rules of the network allow can read these folders, and perhaps change them. You can look at them and end access on the “Files” page.
own-fact-on = Folders: { $count }, the rules decide who

own-read-only = Read only
own-read-only-hint = Devices can read this folder but cannot change or delete its files.
