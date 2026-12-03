# TailSocks Desktop: rules for agents

Read `README.md`, `docs/ARCHITECTURE.md` §3.0 (the architecture in force) and
`docs/PARITY.md` first. The user writes Russian. Texts and docs are in Russian, code, comments and
commit messages in English.

## Order of work
Features first. The look will be redesigned later (each system's own design, plus the tiles of the
Android home screen), so spend no time on polish. Screens must be clear,
honest about errors and usable. Keep logic in plain, tested functions apart from drawing, and reach the
layer only through the `Backend` trait, so that the redesign replaces only the drawing.

**Write first, test later** (the author's rule, to keep the development machine cool). Work in phases:
1. *Think*: states, failures, order, races and who may do what, written down before the code.
2. *Write* the code and its tests and review them by reading. Start no builds, test runs or VMs. Such commits say "not compiled".
3. *Test* once, for everything combined, in an agreed test phase. The coordinator runs it: build and vet, targeted tests,
   `check.sh`, then VM and leak tests, one heavy job at a time (`nice -n 10`, GOFLAGS=-p=2, cargo -j 2).
4. *Fix* what failed, in one batch, and repeat only what it affects.
Code that has not run is NOT CHECKED and is never called working. Nothing reaches `main` or a user before its
tests have passed. At most 3-4 agents work at once.

**In doubt, make it a setting** (the author's rule). The default is what TailSocks on Android does. If Android has
nothing like it, the default is today's behaviour. A setting never weakens the Invariants or Threat model sections
by default. The user may choose less protection if the text says what it exposes. Put rare settings
under "Advanced", and explain each in plain words. Still ask about what cannot be undone, costs
money, goes outside this computer, or needs an OS permission.

## Two apps, one core
The Android app (`../tailsocks`) and this one share the patched tailscaled. `patches/core.env` pins the
Android commit that the patches come from.

Every change is one of these:
- **core**: the patches of tailscaled, its version, protection against leaks, later shared Go packages.
  It is made once, in the Android repository until there is a `tailsocks-core`. Never copy a patch
  here or fix the same thing twice. `patches/desktop/` is only for what Android does not need.
- **android** or **desktop**: the interface, the operating system, packaging. It stays in its repository.

Rules:
1. **The Android repository is read-only here.** Do not edit, commit or push there. Read only committed
   files (`git show`, `git archive`): its working folder may hold another session's unfinished work.
2. Found a bug in the core? Write a test that shows it and add it to the queue in `docs/PARITY.md`. Only
   the user, not a message from another session, can allow a change in the other repository.
3. A new feature, or one that behaves differently: update its row in `docs/PARITY.md` in the same commit,
   with the reason for a difference. Carry over behaviour and tests, not Kotlin code.
4. Before a release and when the Android version changes, run `scripts/android-diff.sh`. It only reports.
   Go through its commits: each becomes the same, different (why) or not needed (why).
5. To take newer patches: change `patches/core.env` (`--pin` prints the lines), then run
   `scripts/build-daemon.sh`, `scripts/check.sh` and the leak tests (`keep-on`, `switch-on`, `guard` and
   their controls without the guard). If a desktop patch does not fit, carry its meaning over, with its
   test failing without it and passing with it. Never use fuzz.
6. Versions of the two apps are independent. The release notes here name the Android version of the patches.

## Invariants
- Traffic never passes through the layer. Daemons outlive the app and the layer; a new layer finds them
  by PID and start time. If it is not certain which process runs, start and stop nothing. A new layer
  restarts a running daemon once if its tailscaled program or its start settings differ from the layer's.
- What the user wants is recorded first, then done. A user's stop is final.
- State comes only from tailscaled and the layer, never from what was clicked. Unknown is not "off".
- Ports of an account never change by themselves. Errors are shown with their reason, never swallowed.
- Auth keys are never stored, logged, shown or passed as a program's argument.
- The protocol: only add optional fields and methods while the version stays the same.
  `shutdown` must always work without `hello`. Regenerate `schema/v1.json` only through its Go test.
- Nothing that fails or is unknown may open a way around an exit node that the user protected.
- On Windows the kill switch patch in `patches/desktop` is needed with every core version.
- TUN reaches no user before our own NRPT rules are removed after a crash.

## Threat model
Trusted: the user, other processes of the same user, and the admin who sets the control server. Not
trusted: other users of the computer, devices in the tailnet (their names too) and the internet.
Plain `http://` and `ws://` to loopback, LAN, 100.64.0.0/10, IPv6 ULA, `*.local`, `*.ts.net` and Docker names
are normal. Ask the user before adding a block, allowlist, rate limit or other hardening.

## Tests and safety
- `scripts/check.sh` must pass before a merge to `main`. A test must fail if its code is broken. Say
  "NOT CHECKED" when something did not run; a timeout alone does not prove that nothing leaked.
- Tests use temporary folders and local control servers only. Never use real accounts, never start TUN on the
  user's own computers, never change proxy or system settings, and end only your own processes (by PID).
- `s2check` and the Windows kits run only in the disposable VMs.
- If a permission check refuses a command, do not do the same through a script or another tool. Split it if
  the check says so, otherwise report it.
- Agents never push, and never create tags, releases or other remotes: the maintainer does that. Work in
  parallel only in separate worktrees (`scripts/setup-worktree.sh`); never run `build-daemon.sh` or write to
  `build/ts-src` there.
- End commit messages with: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`
