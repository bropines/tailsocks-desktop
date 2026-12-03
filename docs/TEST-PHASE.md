# Combined test plan

Run tests on the integrated tree after implementation; one heavy job at a time with `nice -n 10`, `GOFLAGS=-p=2` and `cargo -j 2`. Set `TS_LOGS_DIR` to an existing temporary directory for core tests: upstream `./logpolicy` otherwise writes to the real user directory. A skip, timeout or leak control that does not leak is **NOT CHECKED**. Results apply only to the tested core and configuration.

## Build and schema

Run `scripts/prepare-tree.sh`, `TAILSOCKS_ANDROID=/path/to/tailsocks scripts/build-daemon.sh` and `scripts/build-layer.sh`. Run Go vet and Rust clippy for darwin, linux and windows. Regenerate the schema with `(cd go && go test -count=1 ./internal/protocol -update)`, inspect the diff for intended additions only, then rerun without `-update` and run Rust `same_as_go`. Patches must apply at exact positions; deliberately shifting a hunk must stop preparation without changing the old tree.

**Not checked:** platform execution is not established by cross-platform vet or a successful build.

## Priority checks

| Area | Check and required behavior |
|---|---|
| Login/logout | `TestLogout`, `TestLogoutAndAuthKey`, `TestLogoutCutShort` and cached-network-map tests: failed or interrupted logout must not prevent a later login. |
| DNS | `TestDNSRescue` must not send unrelated names to fallback DNS. With an unavailable exit node, trap UDP and TCP queries to `100.100.100.100`, DoH, split and fallback DNS; compare an unprotected control. |
| Proxies and reach | Test TCP, SOCKS5, CONNECT and UDP before and after closing tailnet access, including another account, IPv4/IPv6 and old flows. Local connections remain usable; tailnet flows end. Test port changes, crashes, `stop_if_open` and intentional breaks in [LAYER-TESTS.md](LAYER-TESTS.md). |
| Core patches | Test SOCKS5 UDP (patches 34 and 52, disabled 22), HTTP control reconnect (35), proxy closure (36 and 37), log rotation and redaction (66), DNS and control recovery (90–96), proxy DNS (99o) and Linux hev bypass (99p). Each deliberate break must fail its matching test. |
| Taildrop | Repeat `TestTaildrop` and `TestTaildropBreaks`; errors including `put Rename error` are failures. Test sender-watch behavior and slow senders. |
| TUN | Follow [TUN-TESTS.md](TUN-TESTS.md): test the real firewall, DNS, daemon tunnel sockets (88), owner, cleanup and failure recovery with leaking controls. |
| App and updates | Test onboarding, proxy presets, QR, device names, update checks, replacement of a running layer and changed core. Verify an old layer is not replaced without consent, only one layer remains and accounts restart only when needed. |
| Share | Test macOS and Windows share dialogs, cancellation and repeated opening without sending anything; preserve file quarantine metadata and hash. Windows manual checks use a disposable VM. |

**Not checked:** any skipped test, leak case without a positive control, real Windows and device behavior not listed as tested below, and the `Instance.Start` reset gap in [LAYER-TESTS.md](LAYER-TESTS.md).

## Full check and VMs

Run `CARGO_BUILD_JOBS=2 GOFLAGS=-p=2 nice -n 10 scripts/check.sh` once. Fix failures, rerun affected checks and then the full check; do not rerun until it happens to pass. In disposable VMs test `keep-on`, `switch-on`, `allow-on`, `guard`, `keep-lan` and controls `keep-off`, `switch-off`, `keep-lan-off`, plus direct DNS and search-domain cases. The trap must observe the expected leak in every control. Repeat after changing the core or protection settings. Test Linux TUN and Windows TUN separately, including actual reboot and recovery. Core proposals are tested in a separate disposable core tree; their defects must reproduce without the fix.

**Not checked:** real sleep, network transitions, Windows and any missing controls; see individual results below and [TUN-TESTS.md](TUN-TESTS.md).

## Latest recorded leak results

Counts are PASS/FAIL/NOT CHECKED; these are historical evidence for the stated builds, not guarantees for later builds.

| Test set | Latest recorded result |
|---|---|
| M1, 71 patches, `1057f6ea` | `keep-on`, `switch-on`, `allow-on` 125/0/0 each; `guard` 7/0/1; `keep-lan` 134/0/0; controls `keep-off`, `switch-off` 120/0/5 and `keep-lan-off` 129/0/5. LAN-proxy 99d included two apparent failures attributed to WireGuard packets to the exit node, not trapped proxy requests; why traffic continued after stopping is NOT CHECKED. |
| 99o, `4738e78`, `sd3` | Same main results; direct DNS allowed and blocked 15/0/0 each. Search-domain control 5/0/3 because the daemon resolver does not append system search domains. LAN-proxy, Mac e2e, `peerapi.py`, VM `-race` and Windows NOT CHECKED. |
| 99p, `p99p` | `keep-on`, `switch-on` 125/0/0; `guard` 7/0/1; controls 120/0/5. No hev tunnel in these checks. `allow-on`, LAN, direct DNS and search domains were not repeated with 99p. |
| Android `d6986a9c`, `repin-d6986` | 72 patches: 39 common, 33 desktop. Main results match 99o; LAN-proxy 99d 157/0/0. `check.sh` passed on macOS (1966 Rust tests, 2 skipped). Three `TestLAN…Sleep` tests also fail on pre-port `f857c2b0`; cause NOT CHECKED. Mac e2e, `peerapi.py`, VM `-race`, Windows, phone and hev 99p cases NOT CHECKED. |

The `guard` unchecked case is Windows-only. Five unchecked control cases did not demonstrate a leak and prove nothing. Earlier macOS core tests had known `TestMinTailscaledNoCLI` and `TestMinTailscaledWithCLI` size failures from patch 66; skip only those with `-skip '^TestMinTailscaled(NoCLI|WithCLI)$'` when applicable. Some upstream proxy-environment tests cannot be isolated on a host with a configured proxy; run them in a clean VM.

## After success

Record results and remaining NOT CHECKED items in `PARITY.md` and the relevant reports. Only then integrate and build the version for review. Release checks, including rerunning leak tests on the exact released core, are in [RELEASE.md](RELEASE.md).
