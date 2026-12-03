# Messages start with "fhist-". They are about the history of sent and received files: search and CSV.

fhist-search = Search by name, device or date
fhist-export = Export CSV
fhist-none = No files have been sent or received yet
fhist-received = received
fhist-unsure = not known if it arrived
fhist-problem = The history cannot be read
fhist-kept = Its file stays as it is. Until it can be read, nothing new is sent, received files wait in the private folder of the account, and nothing is added to the history.
fhist-only-newest = Only the newest files are shown
fhist-last-known = This is what was last known
fhist-info-title = History of files
fhist-info = This account has its own history of up to 500 files that were sent or received, also those that failed or were canceled. Older ones are forgotten. Each attempt has its own line. “Not known if it arrived” means that the device may have the whole file, but has not said so. Dates are the end, in UTC, like 2026-09-21. After a crash they say when that was noticed, and sends from old versions have none.
fhist-store = The history is in taildrop.json in the account’s folder in the TailSocks data folder. On macOS and Linux only you can read that file (0600). It has names, devices, sizes, times and reasons, but nothing of what is in the files. For up to 200 sends and 50 received files it also has their places on this computer, to send them again or show them.
fhist-export-info = The file is UTF-8 with a mark at its start, and has one row for each file that is found, the newest first, as many as the search leaves. It has no paths or folders. Dates are like 2026-09-21T14:13:20+00:00. Text that starts with = + - or @ gets a ' in front, so that a spreadsheet does not run it.
fhist-saved = Saved rows: { $count }. File: { $path }
fhist-failed = Could not save the file: { $reason }
