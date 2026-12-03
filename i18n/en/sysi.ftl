# Messages start with "sysi-". They are about the menus of the system.

sysi-title = Menus and hotkeys
sysi-line = Send files from the file manager, links, hotkeys

# The name of the item in the menu of a file on Windows. The Finder and the
# file managers of Linux have the same one, see packaging/.
sysi-send = Send with TailSocks

sysi-links = Open tailsocks:// links
sysi-links-hint = Programs and websites can then open a page of TailSocks. A link only opens a page. It changes, fills in and sends nothing, and does not start accounts. This adds the key “tailsocks” to your classes in the registry, and turning it off removes it. Other users are not affected.
sysi-menu = “Send with TailSocks” in the menu of files
sysi-menu-hint = It opens the window for sending with the files. Nothing is sent before you choose a device and click “Send”. On Windows 11 it is under “Show more options”. With more than 15 files Windows does not show it: use “Send to”. This adds a key to your classes in the registry, and turning it off removes it. Other users are not affected.
sysi-send-to = TailSocks in “Send to”
sysi-send-to-hint = It opens the window for sending with all selected files. Nothing is sent before you choose a device and click “Send”. This adds a shortcut to your “Send to” folder, and turning it off removes it.
sysi-finder = Send from the Finder
sysi-finder-line = In the menu of files, also under “Services”
sysi-finder-hint = “Send with TailSocks” comes with the app, and macOS shows it when TailSocks is in the Applications folder. It only opens the window for sending. Nothing is sent before you choose a device and click “Send”. You can turn it off in the settings of macOS: Keyboard, Keyboard Shortcuts, Services, Files and Folders. If the app is deleted, it disappears.
sysi-linux = Send from the file manager
sysi-linux-line = Run “./menu.sh add” in the folder of TailSocks
sysi-linux-hint = This adds “Send with TailSocks” to the menu of Nautilus, Nemo, Caja, Dolphin and Thunar, if they are installed, and TailSocks to the menu of the desktop. Nautilus, Nemo and Caja have it under “Scripts”, and Thunar has it under “Send To”. It only opens the window for sending. Nothing is sent before you choose a device and click “Send”. Run “./menu.sh remove” to remove it.

sysi-checking = Asking the system…
sysi-failed = The change failed
sysi-add = Add
sysi-remove = Remove
sysi-repair = Repair
sysi-use-this = Use this one
sysi-part = Only a part of it is there
sysi-part-hint = A change was not finished. “Repair” adds what is missing, and “Remove” removes the rest.
sysi-copy = It starts another copy: { $program }
sysi-replaces = It now starts another copy of TailSocks: { $program }. After this it starts the one below.
sysi-other = It was not added by TailSocks: { $what }
sysi-other-hint = TailSocks does not change or remove entries that it has not added. Change this one in its own program, or in the registry.
sysi-not-chosen = Windows uses something else: { $what }
sysi-not-chosen-hint = TailSocks has added its entry, but another program is chosen for these links. Choose TailSocks in the settings of Windows under Apps, Default apps.
