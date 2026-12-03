# Тесты прослойки и TUN от агента T

Подробности к строкам в [TEST-PHASE.md](TEST-PHASE.md). Команды и таблица поломок оставлены как есть.
**Ничего не запускали.** Поломки — только в общей фазе тестов. В пункте 2 изменений в схеме будет больше: другие
агенты тоже добавляли поля. В пункте 6 предложение сделано для Android `1539d734`; перед проверкой убедиться,
что оно точно подходит к `3a0f3c52`.

Run from the repository root, one heavy job at a time. Run each deliberate break alone, then undo it.
1. Build and vet:
   - `TAILSOCKS_ANDROID=/path/to/tailsocks GOFLAGS=-p=2 nice -n 10 scripts/build-daemon.sh`
   - `(cd go && for os in darwin linux windows; do GOOS=$os GOFLAGS=-p=2 nice -n 10 go vet ./... || exit 1; done)`
2. Schema: run the first command, check that the diff only adds fields and request 57, then run the other two.
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 ./internal/protocol -update)`
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 ./internal/protocol)`
   - `nice -n 10 cargo test -j 2 -p tailsocks-backend same_as_go`
3. TUN: `(cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/tunservice ./internal/tunmac ./internal/tunwin ./internal/wfpblock ./internal/vmonly)`. Then do the breaks in the TUN-TESTS.md table (section А.6).
4. Layer:
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./internal/account ./internal/supervisor)`
   - `(cd go && GOFLAGS=-p=2 nice -n 10 go test -count=1 -run 'RemovedPorts|Reach|Closing|FlowsOfAnother|LiveSettings|StopIsFinished|ProblemsAreVisible' ./internal/server)`

   | Break | Must fail |
   |---|---|
   | don't set the initial `reachChanged` | `TestUpdateReach` |
   | write `close` lines only in default mode, then also for the account's own open proxies | `TestReachPolicy`, both times |
   | don't keep dropped ports in `save` | `TestClosedPorts`, `TestRemovedPortsStayClosed` |
   | leave `closed` out of the policy | `TestUpdateReach` |
   | make `unrecorded` return nil | `TestDaemonWithoutARecord` |
   | release ports after one check | `TestClosedLooks` |
   | skip `finishRemovals` | `TestRemovedPortsStayClosed` |
   | treat `all_closed` as dangerous, then ignore the 60 s | `TestOpenTooLong`, both times |
   | skip the last try, then the setting check, then `left` | `TestStopIfStillOpen`, each time |
   | don't keep `NotSaved` | `TestKeepReachStop` |
   | don't clear `ReachStopped` on start | `TestStopForReach` |

   **No test yet:** removing the reset in `Instance.Start`. `TestKeepReachStop` clears that field by hand, so it wouldn't notice.
5. App: `nice -n 10 cargo test -j 2 -p tailsocks-app`. Breaks: leave `stop_if_open` out of `settings_call` (`sends_only_what_changed` fails), and don't draw `not_saved` (`says_why_the_layer_has_stopped_the_account` fails). Then take one 560×420 screenshot per language.
6. Point 5: do this only in a separate disposable core tree, starting in its `ts-src` folder. `PATCH` is the full path of the proposal.
   - Apply: `patch -p1 -F0 -i "$PATCH"`
   - Test: `GOFLAGS=-p=2 nice -n 10 go test -race -count=1 ./net/tsdial ./net/dns/resolver`. It must pass.
   - Undo only the `tsdial.go` part. The four "refused" cases of `TestExitGuardBeforeTheSystemsRoutes` must fail and its controls must pass. Then run the leak tests.
7. Full check: the coordinator runs `CARGO_BUILD_JOBS=2 GOFLAGS=-p=2 nice -n 10 scripts/check.sh` once on everything combined.
8. Disposable VMs only:
   - **Linux:** TUN-TESTS.md steps, plus DNS with LAN access and a control run.
   - **Windows:** README steps 1–2, the new DNS case, the `admin` pipe, and no false warning while an exit node is in use.
   - **macOS:** Б1 (the anchor list) first, then Б2–Б3; **stop if any of them fails**. Then Б4, Б6а, **Б6б (patch 88: no leak, but its control must show one)** and Б8а–б.
   - A DNS result without a control that shows the leak is NOT CHECKED.

## Смена портов прокси (агент V)
Команды и таблица поломок оставлены как есть. Команды Go — из `go/`. **Ничего не запускали.**

1. `go test -count=1 ./internal/protocol -update`. **`schema/v1.json` must be regenerated**; requests 58–59 are new and may clash with W's.
2. `go vet ./...`, then `go test -count=1 ./internal/account ./internal/doctor`
3. `go test -race -count=1 ./internal/supervisor`
4. `go test -count=1 ./internal/server -run 'AccountPorts|PortsAfterACrash|RemovedPorts|ProblemsAreVisible|OwnProxy|OtherCore|Reach'`
5. `go test -count=1 ./cmd/tailsocks -run 'WantedPort|TestPorts|Usage|Off'`
6. From the root: `cargo test -j 2 -p tailsocks-backend -p tailsocks-app`, one settings screenshot per language, then the coordinator's `check.sh`.

| Deliberate break (restore after each) | Should fail |
|---|---|
| Remove the other-account or `closed` check in `checkPorts` | `TestCheckPorts` |
| Don't add old ports to `closed` in `save` | `TestSetPorts`, `TestPortsAfterACrash` |
| Remove the `otherPorts` check in `updateReach` | `TestSetPortsOrder`, `TestOtherPortsOfTheNextLayer` |
| Remove `notePorts()` from `New` | `TestOtherPortsOfTheNextLayer` |
| Remove the sleep in `closeAndWait` | `TestSetPortsOrder`, `TestUpdateReach` |
| Skip the `find()` check in `SetPorts` | `TestSetPortsWithoutARecord` |
| Replace `giveUpLocked` with `startLocked` | `TestSetPortsDoesNotStart` |
| Call `startLocked` twice with `stopLocked` between, waiting for the first daemon | `TestAccountPorts` (start count) |
| Remove `p.Reach != i.reach()` from `run` | `TestPortsAfterACrash` |
| Check only current ports in `cleanRelays` | `TestRelaysWithOldPorts` |
| Remove `c.moved` from the loop guard | `TestOldPortsInTheEnvironment` |
| Make `moved()` in `apps.rs` return `None` | `warns_while_the_system_uses_an_old_port` |
| Send without the question in `ports.rs` | `changes_only_after_the_question` |
| Remove `Call::Ports` from `notify.rs` | `a_proxy_for_the_control_server_is_the_users_change` |

## TUN в прослойке, CLI и приложении (агент W)
Команды и таблица поломок оставлены как есть, после объединения запросы TUN получили номера 60–64.
**Ничего не запускали.**

Use `nice -n 10`, `GOFLAGS=-p=2` and `cargo -j 2`. Run the Go commands in `go/`.
1. `go vet ./internal/protocol ./internal/client ./internal/server ./cmd/tailsocks` with `GOOS=darwin`, then `linux`, then `windows`
2. `go test -count=1 ./internal/protocol -update`, then check the schema diff
3. `go test -race -count=1 -run TUN ./internal/server ./cmd/tailsocks`. Run `TestTUNCommandsWindows` on Windows.
4. `cargo test -j 2 --locked -p tailsocks-backend same_as_go`, then `cargo test -j 2 --locked -p tailsocks-app` with one filter at a time: `tun`, `languages_have`, `general::notify`
5. From the root: `TAILSOCKS_TUN_PREVIEW=1 TAILSOCKS_TUN_DEMO=STATE cargo run -j 2 -p tailsocks-app -- --demo --page tun --lang ru --screenshot /abs/x.png`. `STATE` is `absent`, `unknown`, `other`, `none`, `off`, `on` or `unsure`; leave it empty for blocking.
6. Coordinator: `check.sh`, then the VMs.

Make these breaks one at a time, see the test fail, then restore:

| Break | Must fail |
|---|---|
| `newTUN` ignores the gate, or accepts any non-empty value | `TestTUNGate` |
| every dial error becomes `absent`, or the empty-state check is removed | `TestTUNProblems` |
| a shared lock around `change` | `TestTUNOff` |
| CLI off reads status first despite `--yes`, or direct access skips `--yes` | `TestTUN` |
| remove one limit text: CLI / app | `TestTUNTexts` / `every_state_limit…` |
| `Noted` no longer forwards `can` | the test in `notify.rs` that checks `noted.can` |
| the block's fallback becomes "off" | `unknown_is_never_off` |
| a poll error keeps the old `tun` | `asks_every_few_seconds…` |
| `renew` keeps `asked` | `old_answers_do_not_count` |
| Off also needs `change.is_none()` or `may_change` | `off_is_always_possible` |
| the Direct radio sends at once | `direct_access_needs_a_yes` |
| "kill switch" in the macOS label | `promises_no_kill_switch` |
