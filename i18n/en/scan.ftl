# Messages start with "scan-". They are about reading a QR code.
scan-title = Read a QR code
scan-line = From a picture
scan-info = The picture is only read on this computer. The camera and the screen are never used. Nothing in a code is opened, run or sent by itself.

# Where the picture comes from
scan-from = Picture
scan-file = File
scan-file-line = Or drop it on this page
scan-file-info = PNG or JPEG, up to 32 MB and 50 million pixels. A screenshot or a photo of the code will do.
scan-file-choose = Choose…
scan-clipboard = Clipboard
scan-clipboard-info = A copied picture, or a copied file with one. The clipboard is only read after you click. macOS may ask you for permission.
scan-clipboard-read = Read
scan-reading = Reading the picture…

# Why nothing was read
scan-empty = There is no picture in the clipboard
scan-too-big = The picture is too large. A file can have up to 32 MB
scan-too-many-pixels = The picture has too many pixels. The limit is 50 million
scan-wrong-type = This is not a PNG or JPEG picture
scan-broken = The picture is damaged and cannot be read
scan-no-code = No QR code was found in the picture
scan-several = There are several different QR codes in the picture. Crop it so that only one is left
scan-not-text = The QR code does not contain text
scan-slow = Reading the picture took too long, so it was stopped. Crop it to just the code
scan-failed = The picture could not be read
scan-several-files = Choose only one picture
scan-no-dialog = The system’s file dialog did not open. On Linux it needs xdg-desktop-portal or zenity. You can also drag the picture here

# What is in the code
scan-found = In this code
scan-is-key = Auth key
scan-is-key-info = This key can add a device to a network. It is never shown and cannot be copied. You can only fill it in where you log in to an account. Nothing is sent until you click "Log in" there.
scan-is-tv = TV sign-in code
scan-is-tv-info = TailSocks on a TV shows this code so that a login key can be sent to it.
scan-tv-off = Turn on TV sign-in in the experimental features
scan-is-link = TailSocks link
scan-is-link-info = It only opens a page of this app. It changes nothing and fills nothing in.
scan-is-wrong-link = Unknown TailSocks link
scan-is-wrong-link-info = TailSocks does not know this link, so it cannot be opened.
scan-is-login = Login link
scan-is-login-info = Whoever made this link is waiting for you to confirm a login. If you confirm it, their device joins your network. Only open a link that you have requested yourself. TailSocks does not open it.
scan-is-server = Web address
scan-is-server-info = This may be the address of a control server or just a website. It is only opened in the browser after a question that shows all of it. "Add account" only fills in the address. Only add a server that you trust: it controls the network of that account.
scan-is-secret = Another key or secret
scan-is-secret-info = It looks like an admin token, a command with a key or a TailCat address. It is not shown, because others may see your screen. Other programs can read what you copy.
scan-is-text = Text
scan-is-text-info = TailSocks does nothing with this text. It may come from anyone, so do not run it as a command unless you understand all of it. Only the beginning of a long text is shown, but all of it is copied.

# What can be done with it
scan-text = Whole text
scan-open = Open
scan-add-account = Add account…
scan-fill-in = Fill in
scan-no-field = No account waits for a login
scan-no-field-line = Add or start one, then read the code again
