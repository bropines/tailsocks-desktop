# Encrypted backup (F175, part 2)

[Русская версия](BACKUP_RU.md)

**The backup holds no node keys, no computer keys and no Tailnet Lock keys. `tailscaled.state` is neither read nor
copied for it.** After restoring into a new account you always need to log in again, and this is stated before the
restore. **Moving keys is a later step, and only with the maintainer's consent** (see the end).

**Backup files from the phone are not read.** Android puts keys in its backup (`SettingsBackup.kt`, `c2224f4b`), and one
key belongs to one device. Those files have no marker at the start, so an unknown binary file is rejected with an
explanation: it is not our backup, and if it comes from a phone, a new login is needed here.

## The file

Code: `go/internal/backup/seal.go`. Size limit: 512 KB.

- **Layout:** type, version, KDF, cipher, parameters, salt (16 bytes) and nonce (24 bytes), then the ciphertext. The
  whole header is AAD.
- **Cryptography:** Argon2id (3 passes, 64 MiB, 4 threads), then XChaCha20-Poly1305.
- **Checks before any computation:** size, version, KDF, cipher and parameters (3 to 10 passes, 64 to 256 MiB, 1 to 8
  threads). Computations run one at a time.
- **Inside:** JSON. After reading, it must match, byte for byte, what TailSocks itself would write. So a new, missing or
  repeated field rejects the whole file: a missing "kill switch" must not be taken as "off".
- **Dependencies:** `x/crypto` and `x/text` directly, in the same versions as before.

### What is in the backup

- **Included:** the export from part 1 (except WebDAV and the local network); the account's name and server; the proxy
  for the control server, with its name and password; the network map setting; the password of the own proxies; the
  saved proxies (`proxy_presets`) with names and passwords. Four tailscaled settings (incoming, subnets, tailnet DNS,
  local network) are known to the layer only while the account is running and logged in. Otherwise they are not in the
  backup, and this is visible.
- **Not included:** ports, "enabled", ByeDPI (its program must not be taken from a file), WebDAV, local network addresses
  (`LAN*`), shared folders (`drive-shares.json`), pairings, TailCat, the admin console, the exit node, the computer's
  name, Serve, certificates, cache, logs, files, TUN. A test forces every new setting into one of the two lists.
- **Auth keys:** in no field. Extra arguments are not stored anywhere. Any text that contains `tskey-`, `hskey-`,
  `privkey:` or the like (also as `%2D`) is rejected when the backup is created and when it is read. A key without such
  a marker cannot be recognised by its text. The app settings are only flags, numbers, short words and home tiles.
- **Home tiles** (`home/layout/portable.rs`, in both files): one string without account IDs, one per layout. Where the
  tiles differ for each account, `@` means "for all". In a plain file a damaged string is skipped on its own and is
  visible. An encrypted backup with a damaged string is rejected entirely. Earlier versions call the tiles unknown and
  reject a backup that has them.

## The password

Entered twice, normalised to NFC, never empty. It travels only in a request over the local socket. It is not stored and
does not reach the log, the arguments, the snapshot or the answers. The fields (and "Cancel") are cleared at once. While
a backup is open, the password is in the app's memory, because it is needed for every account. **It cannot be
recovered.**

## Roles

The app chooses the file, asks, and reads and writes it. The layer encrypts, decrypts, builds the plan, and changes
accounts and saved proxies, through the optional calls `backup.create`, `backup.inspect`, `backup.restore` and
`backup.proxy_presets`. An old layer gives a visible error (or warns that the saved proxies did not get into the
backup).

**Bytes are passed, not a path.** macOS may give access to the chosen file only to the app, while the layer is another
process and lives longer. Also, the same bytes are checked by hash and decrypted.

## Creating a backup

Code: `backup/copy/place.rs`. Accounts are not stopped for a backup: everything is taken from `accounts.json`, the
password files and `proxy-presets/`. They change only under the account's `op` (or the presets mutex), and the backup
reads them under the same lock. The states of different accounts may belong to different moments.

1. A temporary private file in the same folder.
2. `fsync`.
3. Read it back, compare, and decrypt it through the layer.
4. Give it its name, replacing nothing.

The file is whole, or it does not exist. After a failure, only an encrypted file whose name starts with a dot may be
left behind.

How the name is given without replacing anything:

| System | Method |
|---|---|
| macOS and Linux | A hard link; where there is none (FAT, network drives), `renamex_np(RENAME_EXCL)` or `renameat2(RENAME_NOREPLACE)` |
| Windows | `MoveFileExW` without replacing |

If the disk cannot do this, the backup is refused with the reason. The app also refuses a replacement that the system's
dialog offers.

## Restoring

First you see what is in the file, what will change and what weakens protection. The plan consists of the file's hash,
a number, the target and all changes. A different file or a different plan is refused without any change. The app reads
the file again before restoring, so a swap is noticed. Every weakening needs its own answer, and "no" leaves everything
as it is. Unknown counts as weakening: if the backup has no incoming setting, incoming connections stay closed in the
new account unless you say "yes". If the values cannot be compared (DNS, proxies), an answer is needed.

- **By default, a new account:** new IDs and ports, off, a new login needed. The kill switch is written together with the
  account. The four tailscaled settings wait in `accounts.json` and go to tailscaled together with the first login
  through TailSocks. Until then "Connect" does not work. After connecting they are forgotten, and logging out does not
  bring them back. **Logging in through the tailscaled CLI does not use them.**
- **Into an existing account**, only a stopped and disabled one. If it is unknown whether it is running, the restore is
  refused. The question names the account and the changes. The ID, the title, the ports, the server, the login, the exit
  node and the four tailscaled settings stay as they were.
- **A proxy open to the tailnet always has a password:** without one it will not open, and the password of an open proxy
  cannot be removed.
- **Local network:** a restored password opens nothing by itself. If the password becomes different, the same write
  closes the local network addresses together with "open again", and this is shown beforehand. Only the user can open
  them again. If the password is the same, the addresses stay the same. Shared folders are not changed.
- **Saved proxies (`proxy_presets`):** imported separately, in one step (`backup.proxy_presets`). Accounts are not
  changed or started by it. The preview shows only addresses, with no login or password, and whether a login exists.
  Entries with the same name are replaced only with a separate switch. If the file contains `proxy_presets`, an earlier
  TailSocks version that does not know them rejects the whole backup.

## Failures

Restoring an account happens at one moment: the atomic replacement of `accounts.json`. The new passwords are written
before it under new random names, and the old ones are removed after it. So at any moment the account has its old
protection or its new one, entirely. If a password file is missing, the account does not start.

A new account has no entry yet, but its folder with passwords already exists. Its ID is written beforehand to
`restoring.json`, and the next layer deletes that folder if there is no such account. If it is unclear which folder, it
deletes nothing and writes the reason to the log.

For saved proxies, the moment of transition is the `import.note` entry in `proxy-presets/`. Before it, the new files lie
in `.staged`, and on an error or at the next preview they are deleted (if they cannot be deleted, the error is visible).
After it, only the new set is visible, and every next preview first saves `import.note` again and finishes the renames
and deletions.

## Tests

Each has a control or a deliberate break: `go/internal/backup` (including `presets_test.go`), `go/internal/account`
(`presetimport_test.go`), `supervisor/backup_test.go` (a failure and an error at every step), `server/backup_test.go`
and `server/backuppresets_test.go` (secret markers, a swap, the local network and folders, saved proxies, the first
login through a local control server), and `backup/copy` and `settings/backup/copy` in the app.

**Not checked:** a power loss, FAT and network drives, Windows and Linux, the system's file chooser, the real window and
a real network.

## Later: moving keys

**Only with the maintainer's consent.** The node keys would then leave the data folder for the first time. One key
belongs to one device: the relay hands packets to whoever sent last (`derpserver.go`, `lastWriterIsActive`), and the
connection breaks for both. A backup can be restored many times, so two copies cannot be fully excluded. It would need
stopping the account, a confirmation that the earlier copy will never start again (**but not "Log out"**: logging out
revokes the key), a refusal for state protected by a TPM, and a replacement of the folder with a journal and a rollback.
