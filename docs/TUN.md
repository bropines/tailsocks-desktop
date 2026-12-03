# TUN system service

TUN uses a privileged service and `tailscaled`; proxy accounts remain unprivileged and separate. See [TUN-TESTS.md](TUN-TESTS.md) and [TEST-PHASE.md](TEST-PHASE.md) for actual results; a build or unit test does not establish traffic safety. TUN is not ready for general release until naming, NRPT cleanup, owner-only LocalAPI writes and real blocking are verified.

## Responsibilities

The app talks to the user layer, which talks directly to LocalAPI and to `tailsocks-service`. The service starts, monitors, stops and cleans up the privileged daemon; it does not forward LocalAPI, because that would grant unprivileged users root operations such as Serve. It does not carry traffic or use the network; patch 96 delegates an optional network DNS lookup to a separate, minimally privileged process. No new driver is required.

The service protocol has one JSON request and response per connection: `status`, `on`, `off`, `settings`, `take`, plus daemon-only `exit-node` and `control-lookup`. Unknown fields fail closed; `off` works across versions. Status is polled. `service.sock` / Windows `service` pipe is public; `admin.sock` (0600) / `admin` pipe is restricted to root, LocalSystem or elevated administrators. The daemon must also match the service's PID. Limits are eight public connections per user and 64 total, excluding the owner's connections; excess returns `busy`. Only one ordinary mutation waits, but public connection exhaustion can still delay users and owner: an administrator can use `take` or stop and `reset` the service. `running` only means the process exists.

**Not checked:** real platform behavior where no result is recorded in the test plans.

## Ownership (Q26)

The OS identifies callers. Anyone can read `status`; only the owner can use `on`, `off` and `settings`; an elevated administrator uses `take` to assign ownership, including to themselves. First assignment requires an administrator so an arbitrary user cannot redirect system traffic. `take` stops TUN, removes blocking and switches to separate keys and default settings. `off` retains the owner.

Patch 82 passes the owner's UID in `TS_LOCALAPI_OWNER` instead of trusting the profile's operator. The owner gets operator rights, not root-only Serve rights. `TS_DISABLE_SSH_SERVER=1` prevents root access through Tailscale SSH; only an administrator may enable it with `ssh on`. Other users retain upstream status access.

On Linux the service checks the owner's `/etc/passwd` name at assignment, startup, each owner request and every second while running. Missing or changed identity stops TUN and marks `lost` in `state.json` until `take`; blocking remains. UID reuse with the same name between checks remains possible; LDAP/sssd users absent from `/etc/passwd` are not checked. Old keys require manual removal. Windows SIDs are not reused.

## Service lifecycle

`state.json` records owner, desired state and settings; `run.json` records owner, kill switch, PID, start time and boot ID before launch and remains until successful cleanup. Both are root-only. Operations are serialized so `take` cannot race an old owner's `on`.

| Event | Behavior |
|---|---|
| `on` | Save intent, establish required block or clean old traces, check for foreign clients, write `run.json`, start daemon. |
| `off` | Save, stop and attempt safe cleanup; always remove the block, even on error. Report failures and persistence errors. |
| Daemon crash | While blocking, retain traces and block; otherwise clean safely. Retry after 1, 2, 4, 8 and 16 seconds, then `failed`; reset the count after one minute running. |
| Service restart | Reidentify a daemon by PID, start time and boot ID; adopt it if owner and kill switch match. systemd stops the daemon with the service. |
| Unknown process or unreadable state | Do not start or stop an unknown process; fail closed when blocking. Unreadable `state.json` blocks until `take` or `reset`. |
| Stop, shutdown or update | Preserve intent; when blocking, block before stopping and retain traces, otherwise clean up. Updates interrupt TUN; Windows needs versioned directories because running executables cannot be replaced. |
| Uninstall | Stop service, `reset`, remove program; delete keys separately if wanted. |

`waiting` and `failed` show the first and latest distinct consecutive failure. Journaling uses journald on Linux; bounded administrator-only file logging on Windows and macOS is not implemented. Windows startup may write one non-secret error to the public Windows Application log under `TailSocksTUN`; this is **NOT CHECKED** on Windows.

## Cleanup (patch 81)

Cleanup can restore direct DNS, so run it only when our daemon is definitely stopped and no foreign client is present. Never clean automatically while blocking, including after crashes, restarts or unreadable `state.json` / `run.json`. Explicit `off`, `take`, direct-access selection, disabling kill switch, or uninstall `reset` permit cleanup; choosing direct access while TUN runs permits cleanup after a later failure. `reset` also handles missing service state and damaged `run.json`, but refuses if foreign-client checks cannot establish safety.

Report cleanup failures and that direct access may not work; `block: off` alone does not prove connectivity. Retry with `off` or `reset`. `not_started` suppresses a traces warning only when the daemon definitely never started since cleanup; uncertainty means traces may remain. Deleting `run.json` as administrator destroys that evidence. Upstream daemon startup and shutdown can themselves restore DNS, so firewall DNS blocking remains necessary. Windows `--cleanup` is **NOT CHECKED**.

## Other Tailscale clients

Linux upstream startup and `--cleanup` can erase another client's `ts-*` rules. Check for foreign clients immediately before every start and cleanup; conflict or uncertainty prevents both, even on `off`. A 30-second check warns if a client appears later. Detect privileged `tailscaled` and `tailscale0` in the host network namespace, including host-network containers; ignore userspace, unprivileged processes and other namespaces. Renamed processes with a different interface may escape detection. A race remains between checking and action; patch 83 narrows it. The systemd unit starts after the official client without `Conflicts=` or `ExecStopPost=--cleanup`. Apply the same conservative policy on Windows until its isolation is verified.

Other VPNs are allowed but may compete for routes and DNS. Proxy accounts coexist with TUN but must use a separate login and keys; their traffic may traverse the TUN exit node and stops when blocking applies. Coexistence with a real NetBird client and the proxy routing assumption are **NOT CHECKED**.

## Kill switch (Q31)

The owner controls kill switch, off by default. When enabled and TUN fails, default to blocking; direct access is an explicit choice with an IP and DNS privacy warning. Linux `before_routes` (patch 93) and Linux/Windows `control_lookup` (patch 96) default off because they can expose the real address or control-server name. Unknown settings fail closed. No exit node means no block; the daemon must obtain service approval before changing that choice. `block: unknown` is neither protected nor off.

Rules are installed before daemon startup and survive daemon, service, app and layer crashes. Linux restores them before network via `tailsocks-block.service`; Windows uses persistent and boot WFP filters. macOS pf does **not** protect early boot and another program replacing the main ruleset can remove it. Linux boot ordering and Windows persistent-filter recovery require real reboot checks.

The owner can call `tailsocks-service off` or choose direct access; this stops TUN and removes blocking but retains the kill-switch setting. An administrator can `take`, or stop the service and run `sudo tailsocks-service reset`. After removal, Linux can remove only our rules with `sudo nft delete table inet tailsocks_block`; Windows requires a verified standalone recovery method before release. If a full disk prevents saving `off`, blocking can return on restart. A browser cannot log in while blocked: deselect the exit node or use `off` first.

### Linux nftables

`inet tailsocks_block` uses a `postrouting` chain at priority 300 with drop policy, replaced atomically through netlink. It permits loopback, `tailsocks0`, root daemon sockets marked `0x80000/0xff0000`, DHCP, local IPv6 control traffic and optionally private/link-local LAN ranges. TCP and UDP ports 53 and 853 are dropped before the daemon or LAN exception. Without LAN access, bridge containers and replies to LAN clients also stop. Bridged frames bypassing IP routing and root packet sockets are outside this protection; root can use the mark. The Q28 custom LAN allowlist is not implemented.

Patch 84 makes `tailscaled` send `exit-node` via `TS_EXIT_GATE` and wait before applying a choice. The service verifies kernel rules, writes `exit.json` and only then acknowledges; failure blocks the change. Missing, damaged or wrong-owner `exit.json` fails closed; a new daemon unexpectedly losing the choice sets `Lost` until reselection or `off`. The service watches nftables and checks every five seconds, restoring changed rules and reporting `block_note`; packets can leak before restoration, and a stopped service cannot watch. `nft flush ruleset` protection using kernel 6.9+ `persist` is not implemented.

**Not checked:** traffic-level protection and leak window in disposable VMs, real reboot and recovery, coexistence with other VPNs, and Windows recovery. Test with IPv4/IPv6, DNS, containers and a control that actually exposes a leak.

<a id="control-&#1089;&#1077;&#1088;&#1074;&#1077;&#1088;-&#1079;&#1072;&#1076;&#1072;&#1085;&#1085;&#1099;&#1081;-&#1080;&#1084;&#1077;&#1085;&#1077;&#1084;-&#1087;&#1072;&#1090;&#1095;-95-&#1074;&#1086;&#1087;&#1088;&#1086;&#1089;-8"></a>
<a id="&#1087;&#1086;&#1089;&#1083;&#1077;&#1076;&#1085;&#1080;&#1081;-&#1088;&#1077;&#1079;&#1077;&#1088;&#1074;-&#1089;&#1087;&#1088;&#1086;&#1089;&#1080;&#1090;&#1100;-dns-&#1090;&#1077;&#1082;&#1091;&#1097;&#1077;&#1081;-&#1089;&#1077;&#1090;&#1080;-&#1087;&#1072;&#1090;&#1095;-96"></a>
## Linux and Windows: shared behavior

Patch 82 restricts Windows LocalAPI connections by owner SID or LocalSystem; even an elevated administrator must first `take` ownership. Linux permits upstream status reads. `tailsocks-service ssh on` is administrator-only; Windows has no Tailscale SSH server. `off` is the only owner request performed even when saving fails; other mutations require persistence.

Patch 84 waits at most five attempts for `exit-node`; service operation and firewall locks are separate to prevent deadlock. Failure to install a block prevents starting a selected exit node. Windows uses persistent and boot WFP filters, checks them every five seconds, and closes LAN even with `allow LAN access`. Tunnel filters live in a dynamic session; their actual crash and boot behavior requires Windows verification. Patch 83's in-daemon foreign-client check is Linux-only.

DNS on TCP/UDP 53 and 853 is blocked outside the tunnel even for `tailscaled`. This can prevent a named control server from being resolved during recovery (`control_by_name`); a control, DERP or peer on these ports is unavailable (`dns_ports_closed`). DERP DNS only knows its own listed names. Patch 93 prevents direct DoH before system routes exist; Linux offers the confirmed `before_routes` exception, while macOS and Windows use patch 88 instead.

Patch 95 remembers a previously authenticated control URL, IP and Noise key per profile in `control-address.json`, only after normal resolution, a successful connection and network map. It is a last resort under service-managed kill switch and is removed on logout. A changed address or first connection cannot be recovered this way; a wrong key is rejected. Patch 96 optionally asks the current network's DNS on Linux and Windows, disclosing the control name and real IP. It is off by default, rate-limited, confined to the configured name and selected DNS servers, validates replies and removes the temporary firewall exception before using the result. DNS is untrusted and has no DNSSEC; hostile DNS can redirect the connection attempt but cannot impersonate the remembered Noise key. macOS does not offer this because pf cannot safely expire a process-specific exception after a service crash.

Patch 88 binds applicable daemon connections to the tunnel on macOS and Windows when an exit node and kill switch are active. It fails closed if interface, address or route is missing and closes existing tunnel connections on exit-node selection. Serve/Funnel onward connections, subnet-router and app-connector forwarding are not covered; Windows route changes after a connection, `weakhostsend`, SSH child processes and old sockets after sleep also remain risks. The `tailscaled_without_route` limitation remains. **Not checked:** full traffic controls, Windows WFP lifecycle and route changes, lookup exception recovery, WSL2/Hyper-V/Docker, installers and Q28 LAN allowlist.

## macOS service and pf

The root LaunchDaemon `io.github.bropines.tailsocks-desktop.tun` runs binaries under `/Library/PrivilegedHelperTools/TailSocks`, with root-only state under `/Library/Application Support/TailSocks/tun`. Socket credentials identify callers; `admin.sock` is root-only, and membership of `admin` without `sudo` is not administrative authority. The service validates root ownership and non-writability of the executable and every parent directory. The daemon uses `utun842` and group `842842`; if either is unavailable, startup fails. LocalAPI writes are restricted to owner and root; upstream `sudo tailscale` authorization can still grant the owner additional Serve rights.

The `com.apple/000.TailSocks` pf anchor permits loopback, tunnel, root TCP/UDP sockets in group `842842`, DHCP, IPv6 neighbor discovery and optional LAN, while dropping external DNS 53/853 and other traffic. pf cannot identify an executable, so any root process with that group can bypass it. It cannot inspect raw BPF frames or enforce IPv6 hop limits. Existing states from other pf rules can continue. Another ruleset, earlier rule or `set skip on` can bypass protection; the service reports `unknown` rather than modifying foreign rules and checks every five seconds. Protection can leak until restored and at boot before the service starts. A Network Extension could address some limitations but requires a different architecture, signing and user approval.

Patch 86 installs exit-node `/1` routes and a scoped physical default; it verifies routes and removes only its own. Patch 80 gives DNS its own `scutil` key and `/etc/resolver` markers; patch 87 prevents userspace proxy startup from clearing TUN DNS. Crashes can leave DNS unavailable until safe cleanup. Official clients may still conflict on routes or resolver files; non-root App Store extensions may escape detection. Group collision checks do not cover unavailable directory services or every network-directory account. `limits` communicates stable limitation codes even before activation; an empty list means no *known* limitations, and unknown codes must be shown as unknown.

**Recovery:** `off`, `sudo tailsocks-service take UID`, or stop the service and `sudo tailsocks-service reset`. After removal, `sudo pfctl -a 'com.apple/000.TailSocks' -F all` removes our anchor rules only. **Not checked:** real boot, sleep and network changes, installer/signing, foreign VPNs, directory-service edge cases, and pf rules on the target OS; see [TUN-TESTS.md](TUN-TESTS.md).

## App, layer and CLI

TUN is experimental and disabled by default; `TAILSOCKS_TUN_PREVIEW=0` removes layer connectivity and the `tun_preview` capability. The layer stores no TUN state: it queries the service as the current user, polls every five seconds only while the page is visible, and treats failures or stale results as unknown. Other pages do not receive blocking notifications. Mutations can take 50 seconds; `tun_unclear` means the outcome is unknown. `off` remains available regardless of status, with `tailsocks-service off` as fallback.

The app requests system confirmation for TUN activation, installation instructions and `take`; allowing direct access, disabling blocking, `before_routes` and `control_lookup` also require confirmation where applicable. CLI direct-access choices require `--yes`. LAN is a daemon setting, not a service setting. The service exposes `lookup_note` and `lookup_after`; the page shows only the former. Installation commands are displayed, never run automatically; installer packaging is not complete.

TUN has its own login, node and exit selection; it does not convert proxy accounts or open proxies. Only the owner may operate its LocalAPI. A login server must be explicit (`tailscale` for Tailscale); keys are not stored and are redacted from errors. TUN allows inbound tailnet access according to system policy; `TS_TAILNET_REACH_FILE` applies only to proxy mode. Windows patch 99c restricts creation of the daemon pipe to system and administrators; the original vulnerability was reproduced, but the fix requires Windows verification. Windows pipe shutdown now has a 10-second bound (patch 98), tested only with models. UI with real service, Windows and Linux execution, packaging and macOS wording in service errors are **NOT CHECKED**.

## Other settings and platform requirements

Only kill-switch settings are implemented. Planned choices include startup (default off), unattended operation (Windows off; Linux/macOS continue), first owner without admin (off), restarting after a foreign client exits (off), foreign-client warnings (on) and asking before key deletion. Do not make unsafe cleanup, privileged LocalAPI forwarding, unchecked ownership or block removal on failure optional.

Linux uses systemd, `SO_PEERCRED`, root-owned `/var/lib/tailsocks` and nftables. Windows uses a LocalSystem service, caller tokens, protected pipes, `%ProgramData%\TailSocks`, Wintun and WFP; daemon shutdown closes stdin before forced termination. macOS uses LaunchDaemon, socket credentials and pf. Executables, libraries and every parent directory must be administrator-controlled. `tailsocks-lookup` is installed beside the service on Linux and Windows; without it only optional network-DNS lookup is unavailable. `reset` removes `lookup.json` and the exception. Installers, signatures, Q28 and the full system traffic tests remain **NOT CHECKED**.

<a id="tun-&#1095;&#1077;&#1088;&#1077;&#1079;-hev"></a>
## TUN through hev

The three modes are proxy, hev TUN and native TUN. Only one TUN mode runs at once; hev uses one proxy account and the same privileged service. Applications send traffic through hev's TUN to `hev-socks5-tunnel`, then the account's SOCKS5 and exit node. The service stores proxy credentials in root-only `hev.json` and `hev.yml` for recovery. `hev-off`, `off`, `reset` and `take` stop hev; it must not start without protection. ByeDPI in the same account is rejected because its unbound control connection would loop into the tunnel.

Patch 99p binds account daemon sockets to the physical interface to prevent a SOCKS5 routing loop. Linux requires kernel 5.7 or later and nftables. Linux uses `tailsocks-hev`, routing table 8420, `pref 5190` bypass and `pref 5195` tunnel/blackhole. macOS uses `utun843`, `/2` tunnel routes above `/1 -reject` routes and pf anchor `com.apple/001.TailSocksHev`; Windows uses Wintun `TailSocksHev` and WFP. The service checks protection approximately every five seconds and reports `unknown` if it cannot restore it. Linux and macOS have an unprotected early-boot window; Windows uses persistent filters.

**Known leaks:** on macOS, the owner's interface-bound sockets, the owner's local-subnet traffic even without LAN access, and pre-existing owner UDP flows can bypass hev. This is disclosed for beta; a dedicated daemon user is planned. On Linux, interface-bound sockets bypass the tunnel, including owner DNS. Other users' direct DNS is blocked by `inet tailsocks_hev` for ports 53/853; a `systemd-resolved` leak when the uplink also has `~.` was reproduced and a fix verified in a VM laboratory, but the complete service fix remains unverified. Windows LAN is closed while blocking.

DNS uses `100.100.100.100` through SOCKS5 UDP ASSOCIATE, not hev `mapdns`; Linux requires systemd-resolved. Without exit-node or tailnet DNS, public lookup may fail rather than leak. SOCKS5 failure stops forwarded traffic; hev failure leaves blackhole/reject protection and triggers restart. `hevrun.json` records steps before execution for reverse-order recovery. An explicit exit-node removal permits direct behavior under the account's own exit guard; a lost selected node must remain protected.

Build hev-socks5-tunnel 2.20.0 with `scripts/build-hev.sh`; its pinned source and checksum are in `packaging/hev/pin.env`, with MIT license in the package. See [packaging/hev](../packaging/hev/README.md). **Not checked:** full Linux service with 99p and DNS fix, Windows fixes on Windows, macOS early boot and real network transitions, QUIC, and complete app UI. Latest test results are in [TUN-TESTS.md](TUN-TESTS.md).
