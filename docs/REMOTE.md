# Managing this computer from a phone (F110-F116)

[Русская версия](REMOTE_RU.md)

**Done:** login (patch 99f), the server, pairing, status, screens, levels, all operations from section 3, and the
commands. What is done and what is left is written at the end. The feature is experimental, off by default, and turned
on for each account separately after a question. The protocol and the limits are the same as in Android (`c2224f4b`,
`appctr/remote_*.go`). Untrusted parties: other users of the computer, devices of the tailnet, the internet.

## Contents

1. [How the phone connects](#1-how-the-phone-connects)
2. [Codes and tokens](#2-codes-and-tokens)
3. [Permissions](#3-permissions)
4. [Changes with rollback](#4-changes-with-rollback)
5. [What is not possible](#5-what-is-not-possible)
6. [What you see in the app](#6-what-you-see-in-the-app)
7. [Status of the work](#status-of-the-work)
8. [Managing the phone's files from the computer (F117)](#managing-the-phones-files-from-the-computer-f117)

## 1. How the phone connects

There was no ready-made path. Each candidate was rejected:

| Path | Why it cannot be used |
|---|---|
| `127.0.0.1:28115` and WhoIs, as in Android | The port is shared between accounts. Without the layer another user would take it and receive tokens. A device can be impersonated through the source port |
| Serve: TCP and PROXY | Any local process can forge the header, and the port can also be taken. PROXY does not work with a Unix socket |
| Serve: HTTP into a Unix socket | `tailscaled` allows this only for an administrator, and the restriction must not be bypassed |
| Listening on the tailnet address | In proxy mode the system does not have it |

**Patch 99f** (proxy mode only) opens no port and no socket. The layer holds a request to the LocalAPI of its own
account, and `tailscaled` hands it connections to TCP 28115 on **its own** address, together with the source address
from netstack. Write access to the LocalAPI is required: on Linux and macOS the socket folder is mode 0700, and on
Windows the pipe is for the user only. Other accounts, the LAN and Funnel never get here. Only management requests pass
(body up to 4 KiB). The user's own traffic does not go through the layer.

While the feature is on, the account's `tailnet-reach` by default contains `close tcp 28115`. A setting can remove this
line. Then the normal tailnet rules apply, and another user of the computer may get a token when management is stopped.
With protection and without the layer, the connection is refused and does not go to localhost.

Turning it on goes: write the record, close the port, wait 1.2 s, accept. A user program on this port becomes
unreachable from the tailnet, and the question says so. If the port is taken in Serve, the feature cannot be turned on,
and while it is on, Serve does not let TailSocks take the port. If Serve was configured around TailSocks, an error is
shown. An old `tailscaled`, TUN and "do not accept incoming" are also shown as reasons.

**Every request** is checked again with WhoIs by the address without a port (without the proxy map) and with the status
of its own node, without a cache. The node ID and key must be the same as at the start of the connection. If anything
is unknown, or the node is our own, the request is refused. After that, the order of checks is Android's: rate, shape
(no `Origin`, only an IP in `Host`), node, path, token, permissions, and only then the body. Right before the change
itself, already under the account's lock, the node, the token, the permissions and the "feature is on" state are checked
once more.

## 2. Codes and tokens

- **Pairing code:** six digits, only in memory and on the open page, valid 10 minutes, 5 wrong tries across all devices,
  usable once. The code vanishes when you leave the page or the link to the app drops. It is never in commands or MCP.
- **Token:** 256 bits; only its SHA-256 is on disk (mode 0600). It is bound to the node ID, its user and class, the
  account, **our** node ID and the control server. Up to 8 devices. A guest lasts 24 hours, an owner until deleted. The
  clock counts sleep, and a clock set forward does not extend the period.
- **Logout, or a change of node or server,** erases everything until the first answer. If the file cannot be read or
  written, nobody is let in. If a grant was not saved, it does not exist. If a deletion was not saved, it is in force
  now, is shown, and is retried.
- **"On"** only if so recorded in `accounts.json`, and the pairing file exists, can be read and written, and has no "off"
  marker. If turning off could not be written to `accounts.json`, the marker is put in the pairing file. On a full disk
  it may stay empty, incomplete or deleted, and that also counts as "off". The write to `accounts.json` is repeated
  until it succeeds, also by a new layer. When turning on, the marker is removed last: after a failure in the middle,
  management is off.

## 3. Permissions

One table of "operation, class, level". What is not in it is forbidden (in Android that is the owner's right). Unknown
fields give 400.

| Operation | Who |
|---|---|
| Status, the list of exit nodes, settings, confirm, identify, unpair | Guest |
| Select an exit node from the list | Owner, with rollback. A guest only if allowed here |
| `accept_dns`, `accept_routes` | Owner, with rollback |
| `exit_node_lan_access`: turn off only | Owner, with rollback |
| `reconnect_relays` | Owner |
| Stop offering an exit node or networks; `full_control`: turn off only | Owner |
| Offer an exit node or networks | Owner with full access, with rollback |
| **Remove the exit node** | Owner, with rollback, and only if the kill switch is certainly off |

Full access is turned on only here, and the question names what it opens. Remotely, the kill switch can **never** be
weakened, at any level. If the kill switch is on or unknown, you also cannot change `accept_dns` or turn on
`accept_routes`: names and traffic could go around the exit node. Turning off `exit_node_lan_access` and
`accept_routes` is allowed. Each direction of a setting is a separate permission. "Stop offering" takes effect without
rollback. But if the same setting has an unconfirmed change, that change becomes part of it and is rolled back together
with it.

**Guests and exit nodes (stricter than Android, where guests may):** an account switch "Guests can select an exit
node", off by default. The question says that a guest can send this account's traffic through their own device. Turning
it off takes effect at once, and a guest's pending change is rolled back.

**New permissions only after a new "yes".** Next to the pairings, the permissions the user agreed to are recorded (by
the names from the table in `managed/access.go`). What is allowed is what is in both the table and the consent. If a
new version can do more, already paired devices get that only after a question. So a permission name can never start to
mean more: a new permission needs a new name. The first version did not record consent, and for it these are status,
unpair and identify. Together with the "yes", the app sends the permissions from the question, and the layer refuses if
they are different. Consent applies to all paired devices, as the question says. It and the switches are erased together
with all pairings.

**Temporary owner rights (F115).** A guest asks (`POST /v1/elevate/request`: 15 minutes, an hour, 8 hours or until the
end of the pairing, at most a day). The request gives nothing by itself: it waits 5 minutes on the page ("Owner rights
requests"). Pressing "Allow..." calls `managed.elevate` through the confirmation wrapper (`confirm`): **one** system
question (Touch ID, Windows Hello, polkit), mandatory. Where the system cannot ask, other actions go ahead with a note,
but this one is rejected. If it is not confirmed, is cancelled, or the system cannot ask, the request is rejected
(`managed.elevate_no`, in the journal "cancelled" or "the system did not confirm"), and no rights are given. There are no
more questions: not to end the rights ("End now", `managed.elevate_end`), and not to see them. The user's consent must
contain the right `elevate.request` (a new name, so already paired devices get it after a new "yes").

- While the rights are in force, the guest is an owner for the layer (`you.class` is `owner`, `you.elevated` is the time
  left): what the user allowed owners, and no more. Full access is turned on only by the user and is not part of the
  grant. The other side is not affected: the pairing stays a guest pairing.
- The rights are kept **in memory only**. They end by time (the clock counts from the start of the computer, changing the
  date does not extend them, and another start of the computer does not continue them), by the user's decision, when the
  pairing ends (deleted, unpaired, replaced, expired), when management is turned off, and when the node changes. After
  the layer restarts they are gone. Every event is in the journal.
- A change made as an owner is judged again when the rights end: an unconfirmed one is rolled back, like any change of a
  guest who is no longer allowed to make it.
- They are off when management is off. A guest may ask at most twice in a row, then once a minute.

## 4. Changes with rollback

The order is **stricter than Android** (which changes first): under the account's lock, read the old value, write it to
disk, then change. If it cannot be read or written, nothing is changed. The period is 60 s, and confirming is possible
after 5 s and only from the same node. One change waits at a time. A repeat of the same setting keeps the first old
value. If the answer is lost, the change is still under rollback.

- **Rollback of an exit node** restores the earlier choice (ID, IP, auto-select) in one change, even if the node no
  longer exists: connections then stand still. Android would then remove the exit node, and here that would open a direct
  path.
- An empty `AutoExitNode` together with an ID is **not sent**: until auto-select has found a node, `tailscaled` would
  replace such an ID with an empty one. `selectExitNode` was fixed (0abe059). Rolling back to auto-select and to an IP
  is tested on a real `tailscaled`, starting with `auto:any`, which is still waiting for a node.
- **The user comes first:** the user's change of this setting in TailSocks first erases the record, and a change of the
  kill switch erases it once it is written. Importing settings does not erase the record. If it changed the kill switch,
  the rules below decide. If the value is no longer what the phone set, the rollback changes nothing, and "Roll back"
  answers that there is nothing to roll back. The same value set through `tailscale set` cannot be told apart from the
  remote one, and it will be rolled back.
- **A foreign value, but not exactly the user's:** if `tailscaled` set something other than what was asked, that value is
  recorded and rolled back at once. If `tailscaled` did not answer, or the layer ended before the answer, it is unknown
  whose value it is. It stays, and this is a visible problem and not "changed here". Such a change cannot be confirmed.
  While it is unknown whether the first change of the same device is still in force, it is enough for the rollback that
  the right for at least one of them has ended.
- After the layer restarts, an unconfirmed change is rolled back at once. **Limit:** without the layer there is no
  rollback, and `tailscaled` lives with the new value until the layer starts. That is why weakening the kill switch is
  not allowed at all.
- If the account is stopped or not connected, the record waits for the **user**, and the rollback itself starts nothing.
  The reason for the earlier failure does not disappear. Management has no way to start or restart an account, so it
  gets no `lanGrant` and cannot open a proxy to the local network. It also does not turn on or change shared folders: a
  test checks every request to `tailscaled` and every setting in it.
- **The record** lies in a separate file, `managed-change.json`, because the pairing file may be erased whole on
  deletion. If it cannot be read or lacks something, this is visible, and until the user checks the settings the devices
  change nothing. Only the thing we compare against (an old record) may be missing as a whole: then the rules are
  cautious. If the record could not be erased, the change does not count as confirmed.
- **Kill switch** is off only if so recorded, both for the running process and for the next one. If it is on or unknown,
  neither a change nor a rollback makes what exists now weaker. **Exception for the rollback:** the kill switch is
  certainly on now and was before the change, and everything the old value depends on is also the same. Then the user
  chose it. The rollback rules are in the table below.
- **Login:** the record holds the account, the node ID and the control server. If the login is different, or the record
  does not have it (an old record), the old value is not used and not compared with anything: the user sees the reason
  and decides. If the login is unknown (the account is not connected), the rollback waits. The profile and the login are
  checked again after writing. If they are different or unknown, the record stays with a reason and nothing more is
  written. The value is written conditionally (patch 99l): the profile and the node must be the same, or `tailscaled`
  rejects it. **Limit** (only with an old `tailscaled` without 99l): the login may change between the check and the write
  of the value, and then it lands there.
- **Immediate rollback** (as soon as the account's current operation ends): the pairing was deleted, expired or created
  again; management or the right was turned off; "Disconnect all"; the login changed. The cause stays in force even if
  everything was turned on again at once, or if a second change of the same device failed: then the first is rolled
  back at once. If the `tailscaled` profile was deleted, the record is erased, and "Roll back" answers that there is
  nothing to roll back: in a new profile the old exit node would be foreign. But if the rollback was being written just
  then, the record stays with a reason. If a different profile is current, the rollback waits for the former one.
- `tailscaled` cannot offer itself as an exit node and use another one at the same time. If after "remove the exit
  node" the user offers this computer themselves, the rollback is refused with that reason.
- Subnets cannot be changed if only half of the internet is offered (one of the two routes). If the app connector is on,
  single addresses cannot be offered. Otherwise a rollback would not restore the same thing.
- With the connector, single addresses are not visible in the setting but are offered. So the record holds the whole list
  and whether the connector was on. If this changed or is unknown, only the whole list is compared: if it is the same,
  there is nothing to roll back, otherwise the record stays with a reason. If the list was changed elsewhere but still
  contains what only the device added, that is also a visible problem.
- If the rollback fails, the value stays, the reason is visible, and it is tried again (pauses from 5 s to a minute). If
  there was no answer to the change, there are no other changes until the rollback. If `tailscaled` set something else
  instead of the old value, that is also a failure, and the record stays.
- While a change or a rollback with its check is in progress, there is no "keep" decision for the user. If the record
  was erased and `tailscaled` did not accept the user's change, the value stays as it was and there will be no rollback:
  the user sees the error and decides.
- If it is unknown whether the rollback was written, "Keep" reads the value under the account's lock. It keeps the
  device's value at once, and for another one it first says what the value is and keeps it on the second press. If the
  value cannot be read, the record stays. If the login is different, the first answer says so.

### When a rollback could weaken something

The rules are in `managed/undorules.go`, and every row is tested in `TestUndoTable` together with the allowed case.
"Needs" is the condition for rolling back. If it is not met, or what is needed is not in the record (an old record), the
value stays, the reason is visible, and the user decides.

| Rollback | Kill switch certainly off | On now and before the change | On only now | Unknown (now or before the change) |
|---|---|---|---|---|
| LAN or subnets of other devices: turn on again | roll back | needs: exit node the same | no | no |
| Tailnet DNS: both on and off | roll back | needs: exit node the same | no | no |
| A setting not in the table | roll back | needs: exit node the same | no | no |
| LAN or subnets: turn off again | roll back | roll back | roll back | roll back |
| Exit node: restore "no exit node" | roll back | roll back | no | no |
| Exit node: restore a node, IP or auto-select instead of another | roll back | needs: LAN and subnets no more open than before, DNS the same | same | same |
| **Everything above except "turn off again":** also needs | none | the kill switch settings the same (and the kill switch itself, networks, direct DNS, CGNAT, search domains) | same | same |
| Exit node: restore it when there is none now | roll back | roll back | roll back | roll back |
| Offer more (networks or itself as an exit node) | Does not depend on the kill switch. Needs: incoming is blocked now, or was certainly not before the change | same | same | same |
| Offer less | roll back | roll back | roll back | roll back |

"The same" means the same ID, IP and auto-select, but the node that auto-select found may be different. If `tailscaled`
itself replaced an IP with an ID, it is no longer "certainly the same". If another exit node was selected and then the
earlier one, the rollback goes ahead. If a device changes the same thing twice, the comparison is with the value before
the first change.

What else may change before the rollback:

| What changed | What we do |
|---|---|
| Kill switch, its networks, direct DNS, CGNAT or search domains | By the user in TailSocks: the record is erased once the change is written. An import, or a failure before erasing: as in the table, the kill switch settings are in the record |
| Exit node by any means: TailSocks, CLI, another client | As in the table: we compare what `tailscaled` says on every rollback attempt |
| LAN, subnets of other devices, DNS | They affect the rollback of the exit node (table). They do not affect each other's rollback: the user chose each of these settings together with this exit node |
| Offering to be an exit node | `tailscaled` does not allow offering itself and using another exit node at once, and this reason is visible |
| Offered networks | This is the traffic of other devices, and it does not go through our exit node. It affects nothing else |
| "Do not accept incoming" | Matters for what the rollback would offer again (table). It affects nothing else |
| SSH | It opens only this computer, and no old value changes that. We do nothing |
| App connector | See above |

**Another client between the check and the write.** A change and a rollback are written conditionally (patch 99l,
`PATCH /prefs` and `set-use-exit-node-enabled` with the header `Tailsocks-Prefs-If`). The condition holds the profile,
the node, the control server, and all the settings from which the layer assembled what the rules checked: the exit node
(without the node auto-select found), the earlier exit node, LAN, subnets, DNS, "do not accept incoming", the connector
and the offered networks. The layer compares them with what it read once more, and `tailscaled` checks them under its
own lock in the same step as the write. If anything differs, nothing changes: the device gets the refusal "another
client has changed the settings..." (409 `refused`), and nothing is written. The rollback stays recorded with that
reason, the marker is removed, and the next attempt looks at what exists then. The user sees the reason and may decide.
Returning the device's value after such a race goes without the condition: it closes and does not open.

**With an old `tailscaled` (without 99l)** the header is not noticed, and the write goes unconditionally, as before. The
layer sees this from the answer (no `Tailsocks-Prefs-If-Checked`) and writes a line about patch 99l to the account log.
Then everything below applies. The answer to the write shows the settings right after it. The layer checks it by the
same table, and if the old value is now not allowed, it returns the device's value at once. A marker is on disk before
the write. If the value could not be returned, or the layer ended earlier, the next attempt does it, including that of a
new layer. Without this marker on disk, a rollback opens nothing. "No exit node" with the kill switch is restored by the
call `set-use-exit-node-enabled`: `tailscaled` remembers the ID of the disabled node. If it is not the device's node,
the layer returns it at once, and the rollback is finished. **Limit:** between these two writes there is a moment in
which the old value is in force. If the layer ends exactly then, it stays in force until the layer starts. With 99l
there is no such moment: that write is rejected. If another client selected an exit node at the same moment, and the
rollback restores a node and not "no exit node", the client's choice is lost. Once the write has started, the check and
the return also go without the app, each with its own deadline.

**The marker does not prove that the rollback was written.**

- An attempt sees the device's value: the marker is first removed on disk (if that fails, we go no further), and only
  then are the rules checked. The old value after that counts as the user's choice.
- The marker is there, and the old value is current. If the rules allow it, the rollback is finished. If not, the
  device's value is restored only if without it a path around the exit node would remain. Otherwise we change nothing,
  and the user decides.
- Before the rollback it was an IP, and now it is an ID. If that is the device's value, we roll back once more. Only a
  node that currently has this IP by WhoIs counts as the old one, otherwise the user decides.
- **Limit:** if the rollback failed and the user opened LAN, subnets or DNS through the CLI, or removed the exit node,
  before the next attempt, their choice cannot be told from the rollback. If it opens a path around the exit node, the
  device's value comes back. If `tailscaled` carries out a request it had not yet answered after the marker was removed,
  the old value is taken as the user's choice.

## 5. What is not possible

| What | Android | Here |
|---|---|---|
| Keys, passwords, login, logout, accounts, the server and proxy of management, stop | Never | Never |
| Serve, Funnel, system permissions (granting), own codes and pairings | Never | Never |
| ByeDPI and other programs, the admin console, the kill switch | No | Never |
| TUN | With rollback | Never |
| `reconnect` (restart), autostart, `keep_awake` | Yes | No: after a failure it cannot be fixed remotely; these are settings of the whole computer |
| Android permission requests | Yes | No: there are no such permissions |
| Taildrive, shared folders, files, Taildrop, the `tailscaled` report and log | With a level and file access | No: on a PC this would be `~/.ssh` and `C:\`. File access is always "closed" |

The phone sees only what is available: `can`, `caps` and the list of settings are built from the same table. For an old
phone (without `X-Tailsocks-Remote: 2`), changes with rollback are forbidden: it would not confirm them.

## 6. What you see in the app

- **"Managed from..."**: devices, class, expiry, last contact, deletion. The number of devices is on the home screen, and
  the login and the open permissions are in "What is reachable from outside".
- **The journal:** 100 entries, refusals from one node at most once in 10 minutes, with no codes or tokens. Repeated
  "identify" and relay connections of one device make one entry with a counter, the time of the last time and a new
  number, so it is news again.
  - A pairing, a blocked code, a reset and a failed rollback, if not yet seen, are shown first and deleted from the
    journal last.
  - After them come the last confirmed change of each device and setting, together with the value.
  - Of the rest, a device pushes out its own old entries first. Up to 11 ordinary entries remain for it: otherwise in a
    full journal a new device would have only one.
  - The page shows up to 8 news items. "Got it" marks only those shown, and the others appear after them.
  - A pairing is always announced, and changes are announced by a setting (on by default). If the app is closed, they are
    shown when it opens. The lock screen has no device names, only the account name.
- **"Disconnect all remote management"** works for all accounts: first the record, then the connections are cut, codes
  and pairings are erased, and a pending change is rolled back (if that fails, it is visible and is repeated). An
  operation that has already started finishes before the rollback. Turning it on again needs new codes, and while the old
  ones are not erased, it cannot be turned on. It also works when the write fails. If neither of the two files (section
  2) was written, an error is shown on screen: after a restart the old state may return. This error and the "Turn off"
  button stay until "on" or "off" is written, whatever happens with the account and `tailscaled`. The same holds for an
  ordinary turn-off.

## Status of the work

**The order of work:** 99f with tests; the server, pairing and status; changes with rollback; levels; screens; commands
(show, remove, disconnect all). Every prohibition is tested together with the allowed case. The F117 manager is tested
with this server on two real `tailscaled` processes and a test control server. Real phones, Windows and Headscale are
checked separately.

### Done in the layer

Code: `go/internal/managed`, `managed.go` in `supervisor`, `server`, `account` and `protocol`. It covers `hello`,
`pair`, `status`, `unpair`, `identify`, refusals with a reason for the rest from section 5, the journal and
notifications, and turning off one account and all of them at once.

- "On" is stored in `accounts.json`, apart from the settings: an old copy of the settings will not turn it on again.
  "Disconnect all" sets `managed_wipe` in the same write, and turning on first erases the pairings.
- Turning off does not wait for account operations and beats a turn-on that is still waiting. An ordinary turn-off keeps
  the pairings, as Android does. The `close` line is sent only after "off" is written.
- If port protection is on, before every accept the layer checks that `close tcp 28115` is really in the account's file.
- A request remembers its "epoch": `tailscaled` answers received before turning off, logging out or a node change have
  no effect. A code lives while the page renews it (`ManagedCodeLease`, 15 s).
- To `identify` we answer `unseen`: the layer does not know whether a person has seen it.

**Changes** (`change.go`, `access.go`, and `managedchange.go` in `supervisor`): `exit-nodes`, `exit-node`, `confirm`, the
rollback and the consent. Under the account's lock the layer asks `tailscaled` again who is asking, and does the check
of the token, the permissions and the epoch, and the write, in one step. A disabled exit node cannot be selected: the
same holds for the user. Rolling back to an ID, an IP, `auto:any` and to "no exit node" is tested on a real
`tailscaled`, and `auto:any` and an IP also after `tailscaled` and the layer restart.

**Settings and levels** (`settings.go`): `settings`, `actions` (only `reconnect_relays`, at most once in 5 s) and
`advertise` in the status. What the computer offers is visible only after a new consent. On a real `tailscaled`,
`accept_dns` and subnets with rollback next to an offered exit node were tested.

### Done in the commands

`tailsocks managed show`, `remove` and `end`. `end` erases the pairings of all accounts, so without `--yes` it only says
so. Turning on, showing the code and giving permissions are possible only in the app. `tailsocksd` does not run these
commands.

### Done in the app

Code: `screens/managed.rs` and the `managed` folder, texts in `managed.ftl`. It has a page in the settings, the `managed`
group in `experimental.rs`, a warning on the home screen, a line in "What is reachable from outside", and a system
notification without device names.

- Calls that open something are created only by a "yes" in a question (`managed/ask.rs`). What a paired device will be
  able to do, the question takes from the layer (`ManagedPage.rights`, the same table that checks the requests). While
  this is unknown, "yes" cannot be pressed. If earlier pairings remain, the question says they will work again. Before
  showing a code there is a question of its own: it opens more.
- The code lives only on the drawn page. Another account, turning off and leaving the page erase it, and if reporting
  this failed, it disappears by itself (15 s).
- Turning off has a call of its own: it does not wait for others, is available also during turning on, and also if the
  previous turn-off was not written. "Disconnect all" asks, because it erases the pairings of all accounts.
- Before writing "on", the layer briefly asks `tailscaled` for the connections and releases them at once. So an old
  `tailscaled`, and a program that already takes them, give a refusal before the write. If the account does not accept
  incoming connections, it can be turned on, but no code is issued, and the reason is visible.
- At the top of the page and on the home screen you see a change that is not yet confirmed: who made it, what it was and
  what it became. The page also has the deadline and the buttons "Roll back" and "Keep". What is new, and guests, form
  a separate section.
- Notifications about changes are turned off separately. A failed rollback is announced together with pairings: it has no
  switch of its own.
- `tailsocksd` turns all this on through `Options.Managed`.

### Left to do

1. **The maintainer decides:** whether port 28115 is closed while pairings exist but management is off. Now, after
   turning off, a phone that does not know about it may send a token to the program on that port. If the port is not
   opened, the user's program on it stays unreachable from the tailnet until the pairings are deleted.
2. Test on real phones, on Windows, with Headscale and with the computer sleeping.

## Managing the phone's files from the computer (F117)

After pairing, the lists of received files, of storage and of shared folders are requested with a button, if the device
allows access. Deleting, saving, sending and changing shared folders need confirmation. A request is sent once, and a
lost answer means an unknown result. "Send me" starts Taildrop on the device, and the file arrives in the chosen folder
of the computer's account. The device shows the state of sending and its errors, and Taildrop of the computer shows the
errors of saving. Availability depends on the permissions, on full control and on the file setting on the device. There
is no system check of the screen lock before a list is shown here. A real phone: NOT CHECKED.
