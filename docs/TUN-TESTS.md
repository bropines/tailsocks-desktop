# TUN test plan

See [TUN.md](TUN.md) for design and [TEST-PHASE.md](TEST-PHASE.md) for combined tests. Use disposable VMs for firewall, routes and traffic. Run one heavy job at a time with `nice -n 10` and `GOFLAGS=-p=2`. A timeout, skipped test or control that fails to demonstrate the leak is **NOT CHECKED**, not a pass. Repeat relevant tests after a core, service or protection change.

## Build and unit checks

```bash
TAILSOCKS_ANDROID=/path/to/tailsocks GOFLAGS=-p=2 nice -n 10 scripts/build-daemon.sh
cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunservice ./internal/tunmac ./internal/tunwin ./internal/wfpblock ./internal/vmonly
```

Run `go vet` for `darwin`, `linux` and `windows`, including changed core packages. Check schema changes, run the protocol test and Rust `same_as_go`; then run `CARGO_BUILD_JOBS=2 GOFLAGS=-p=2 nice -n 10 scripts/check.sh` once on the integrated tree. Break protections individually and restore each change: verify exit-node ordering, owner checks, `off` even when persistence fails, foreign-client checks and firewall rules make the corresponding tests fail. Run Linux `tunservice` as both user and root, including `TestNFT` and `TestNFTLookup`. A test that requires source files, such as `TestDaemonCheckIsTheSame`, cannot pass in a VM without them.

**Not checked:** model tests do not establish packet filtering, real reboot behavior or platform API semantics.

## Native TUN: traffic and recovery

Use a packet trap and a control without protection that actually leaks. Check IPv4 and IPv6, TCP, UDP, DNS, direct and tunneled flows; a silent trap alone proves nothing. Verify startup, exit-node selection before traffic, unavailable and lost exit nodes, daemon/service crashes, `KILL`, shutdown, damaged state, disk full, foreign clients, owner changes, rule removal, login, and `off`, `take`, `reset` and uninstall recovery. Test real reboot from the first network activity, and watch for unclassified traffic as well as expected flows.

| Test set | Latest recorded result and limits |
|---|---|
| Linux native, 2026-12-01, `4ec148c`, Android `c2224f4b` | 41 PASS, 0 FAIL, 1 NOT CHECKED (`nft` unavailable). Protected test cases and UDP reboot probes showed no trapped packets; controls leaked. Earlier rule-removal runs leaked before restoration, so the gap remains. `other_client` did not capture all traffic reliably and its corrected test was not rerun. |
| macOS native, 2026-12-01 | VM checks established pf anchor, owner and packet-filter behavior. Clearing or replacing the main ruleset, earlier rules and `set skip on` allowed traffic and produced `unknown`; removal and restoration allowed a short leak. Boot probing does not remove the known early-boot gap. |
| Windows native | Real WFP, pipe and boot behavior require Windows VM checks; model tests alone do not prove protection. |

Linux reboot tests covered UDP only, not TCP, DNS, ping, containers, a second user or traffic from the real VM interface before the laboratory started. Disk-write failure on exit-node recording was only unit-tested. **Not checked:** corrected `other_client`, real `ErrLeftover`, full-disk `reset` without prior `off`, distributions and kernels beyond the test VM, Docker, competing firewalls, x86-64, sleep and network changes.

## Network DNS lookup (patch 96)

Build patch 96; schema additions are `control_lookup`, `lookup_note`, `lookup_after` and request 67. Run `scripts/break-tests.py lookup`, parser fuzzing and relevant `netask`, `tunservice`, `tunwin`, `wfpblock`, `controladdr` and daemon tests. The recorded Linux tests included real packets and kernel expiry; all 44 deliberate breaks were detected. Test full recovery with two isolated VMs: old saved address first, only configured A/AAAA queries when enabled, no repeated lookup during the ten-minute limit, changed network or client disconnect removes the exception, and a wrong server key is rejected. Test DNS servers reached through subnet routes, multiple adapters, VPN routes and `rp_filter`.

**Not checked:** complete two-VM path, NetworkManager variants and Windows WFP exception creation, removal and cross-session behavior. Each prohibited sender and destination needs a leaking control.

<a id="&#1088;&#1077;&#1079;&#1091;&#1083;&#1100;&#1090;&#1072;&#1090;&#1099;-2026-12-01"></a>
## macOS

Check pf anchor enumeration and `from (utun842)` before the interface exists before testing the rest. Then check root group and socket permissions, traffic with and without LAN, DNS, patch 88 with TCP and UDP and IPv4/IPv6, foreign rules and anchors, `set skip on`, service and daemon crashes, reboot and every recovery path. For patch 88, remove or replace the route and demonstrate an actual direct leak without the patch; without that control the protection is **NOT CHECKED**. Check the original client and other VPN coexistence in a disposable VM.

**Not checked:** early boot, real sleep or network changes, Internet Sharing, competing VPNs, installers, Intel, and behavior not exercised by the VM. pf does not guarantee a complete kill switch.

<a id="tun-&#1095;&#1077;&#1088;&#1077;&#1079;-hev-macos-2026-12-02-mac-tun"></a>
<a id="tun-&#1095;&#1077;&#1088;&#1077;&#1079;-hev-windows-2026-12-03-&#1074;&#1084;-pc"></a>
## hev TUN

| Test set | Latest recorded result and limits |
|---|---|
| macOS, 2026-12-02 | VM rerun verified LAN access and stopping pre-existing owner TCP flows. Owner interface-bound sockets, local-subnet access and existing UDP flows remain disclosed leaks. |
| Windows, 2026-12-03 | Initial VM run found adapter GUID failure and a direct-traffic path after rejected daemon path, plus missing-filter recovery and `take` defects. Fixes were made but **not rerun on Windows**. |
| Linux, 2026-12-03 | VM rerun established hev and protection but exposed daemon self-routing; patch 99p passed a separate manual Debian arm64 laboratory with a leaking control, not the integrated service. A later PC test exposed `systemd-resolved` DNS leakage; the nftables fix passed a separate VM laboratory. |

Retest end-to-end startup, SOCKS5 failure, hev/service crash, rule deletion, `off`, `take`, `reset`, reboot, DNS and a lost exit node. Windows must retest GUID, rejected executable path, every WFP filter, IPv6 metric and SOCKS5 failure. Linux must retest the integrated service, 99p, DNS fix, interface changes and kernels below 5.7. macOS must test early boot, actual UI, Intel, global IPv6, QUIC, sleep and network changes. **Not checked:** the listed cases and any test without a working leak control.
