# Building, checking and packaging

[Русская версия](BUILDING_RU.md)

## Quick build

Three steps: install the tools, clone, run one script.

```sh
git clone https://github.com/bropines/tailsocks-desktop && cd tailsocks-desktop && scripts/build.sh
```

`scripts/build.sh` checks your tools first. If something is missing it prints the exact command for your system and stops;
it never installs anything and never runs `sudo` itself. Then it fetches the pinned Android repository (the patches of
`tailscaled` come from it), builds the patched `tailscaled` and our Go programs, builds the app and makes a package in
`build/package`. The first build takes several minutes and downloads about 6 MB of Tailscale source plus the Go and Rust
dependencies.

You need these tools (the versions are the ones the project is tested with):

| Tool | Version |
|---|---|
| Go | 1.21 or newer; it downloads the exact toolchain named in `go/go.mod` by itself |
| Rust (`rustup`) | the version in `.github/workflows/build.yml` (`RUSTUP_TOOLCHAIN`) or newer |
| C compiler and linker | any `cc`, `gcc` or `clang` |
| `git`, `curl`, `tar`, `patch`, `python3` | any |
| `objdump` (Linux) | from `binutils` |

Install them with one of these lines (the script prints the same for your system):

**Debian, Ubuntu, Mint**
```sh
sudo apt update && sudo apt install -y build-essential git curl patch python3 binutils
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh   # Rust; then open a new shell
# Go: https://go.dev/dl/ (the Go in apt is often too old)
```

**Fedora, RHEL**
```sh
sudo dnf install -y gcc make git curl patch python3 binutils
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
# Go: sudo dnf install -y golang (if it is 1.21 or newer), or https://go.dev/dl/
```

**Arch, Manjaro**
```sh
sudo pacman -S --needed base-devel git curl patch python binutils go rustup && rustup default stable
```

**openSUSE**
```sh
sudo zypper install -y gcc make git curl patch python3 binutils go
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
```

**macOS**
```sh
xcode-select --install
brew install go
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh
```

**Windows** (run everything in Git Bash)
```sh
git config --global core.autocrlf false   # BEFORE cloning, otherwise the patches stop fitting
winget install Git.Git Python.Python.3.12 GoLang.Go Rustlang.Rustup
winget install Microsoft.VisualStudio.2022.BuildTools --override "--wait --quiet --add Microsoft.VisualStudio.Workload.VCTools"
# Chocolatey: choco install git python golang rustup.install visualstudio2022buildtools visualstudio2022-workload-vctools
```

On Linux no GUI development packages are needed to build: X11, Wayland and the tray are opened at run time. To run the
window you need a normal desktop session (X11 or Wayland). If the window does not open, install your distribution's
`libxkbcommon`, `libwayland-client` and `libxcb` packages (usually already present); a tray icon on GNOME needs the
AppIndicator extension. Not verified on every distribution.

After the build the script prints where the package is and how to run it, for example
`build/package/TailSocks-<version>-<system>/`. To try the window without an account:

```sh
cargo run -p tailsocks-app -- --demo
```

Flags of `scripts/build.sh`:

| Flag | What it does |
|---|---|
| (none) | quick build: no ByeDPI, no hev (TUN), no macOS widgets (`TAILSOCKS_BYEDPI=no TAILSOCKS_HEV=no TAILSOCKS_WIDGETS=no`) |
| `--full` | also builds ByeDPI and hev from their pinned sources (downloaded and checked by SHA-256) and, on macOS, the widgets (needs full Xcode) |
| `--check` | runs `scripts/check.sh` afterwards |
| `--help` | prints the usage |

Useful environment variables: `TAILSOCKS_ANDROID=PATH` (use your own clone of the Android repository instead of fetching
the pinned commit), `CARGO_BUILD_JOBS=3 GOFLAGS=-p=2` (lower load), `RUSTC_WRAPPER=sccache` (cache Rust builds),
`GOFLAGS=-trimpath`. Running the script again is safe: finished steps are skipped.

## What the scripts do

The same steps by hand, if you want them one at a time:

```sh
scripts/fetch-android.sh     # build/android: a small clone at the pinned commit (skip it if you have ../tailsocks and set TAILSOCKS_ANDROID)
scripts/build-daemon.sh      # build/ts-src + tailscaled + our Go programs in build/bin/OS-ARCH
scripts/package.sh           # the package in build/package
```

The Android repository is needed for the patches of the exact commit named in `patches/core.env`; its working folder is
never read, only committed files. `build-daemon.sh` downloads the official Tailscale archive (about 6 MB), checks its
SHA-256 and applies the patches only if they fit exactly. Details: [patches/README.md](../patches/README.md). Do not run it
from a git worktree: the tree is shared. Use `scripts/setup-worktree.sh PATH_TO_MAIN_CHECKOUT` instead. After edits in
`go/` run `scripts/build-layer.sh`.

What changed in Android since our commit:
```sh
scripts/android-diff.sh
```

## Check everything
```sh
scripts/check.sh
```
It checks formatting, runs clippy and `go vet` for three systems and all tests, including those with a real `tailscaled`.
Translations and `schema/v1.json` are checked by the ordinary tests. The script stops at the first error and skips
nothing. If the daemon or a Rust target is missing it tells you the command. Tests run only on the current system. To load
the computer less:
```sh
CARGO_BUILD_JOBS=3 GOFLAGS=-p=2 scripts/check.sh
```
`TEST_PARALLEL` is how many parallel tests of one Go package run at once, 6 by default. They mostly wait for `tailscaled`,
so a fast computer can take more, for example `TEST_PARALLEL=12`. Do not make new tests for leaks, ports or timing
parallel. The rules and old exceptions are at the top of `go/internal/server/server_test.go`.

Run `go test` by hand with `-count=1`: the Go cache does not notice changes in `schema/` or a new `tailscaled`.

## Quick check
```sh
scripts/quick.sh main
```
The everyday check for work and for merging into `main`. It checks formatting, and runs clippy, `go vet` and tests only for
what changed after the given commit (and what is not yet committed) and for everything that depends on it.
`scripts/affected.py` finds the dependencies. If it cannot tell what is affected (for example patches, `schema/`, scripts,
Go build conditions or dependency versions), it tests nothing, fails and asks for `check.sh`. **It is not a full check.**
At the end it lists what it skipped. Before merging into `main` and before a release you need `scripts/check.sh`.

## Package
```sh
scripts/package.sh
```
`build/package` gets a folder, its archive and the archive's SHA-256, and the folder has `SHA256SUMS`. Inside are the app,
`tailsocksd`, `tailscaled`, the CLIs `tailscale`, `tailsocks` and `tailsocks-cat`, and `ciadpi` (ByeDPI), plus the licences of
Tailscale, Go, Go modules, Rust, crates, fonts and ByeDPI. If a licence is missing the script stops. You can name a target:
`darwin-arm64`, `darwin-amd64`, `windows-amd64`, `linux-amd64` or `linux-arm64`. A package is built on its own system and
processor; only a Mac builds both macOS packages.

### ByeDPI, hev and widgets (optional parts)
`package.sh` expects them unless you turn them off: `TAILSOCKS_BYEDPI=no`, `TAILSOCKS_HEV=no`, `TAILSOCKS_WIDGETS=no`.
`scripts/build.sh --full` builds all of them for you; by hand:

- **ByeDPI** (`ciadpi`) is built before packaging from a source archive that is checked against a pinned list:
  `scripts/build-byedpi.sh byedpi-source.tar.gz`. For another target put `GOOS` and `GOARCH` before the command; for Windows
  you need mingw-w64. How to make the archive and what each system needs: [packaging/byedpi](../packaging/byedpi/README.md)
  (in Russian). After a change of `pin.env` you need a new archive and a new `ciadpi`: the old ones are rejected. **ByeDPI was
  not built on Linux and Windows yet.** Without it the package builds only with `TAILSOCKS_BYEDPI=no`; tests with the real
  program are then skipped as NOT CHECKED. `TAILSOCKS_CIADPI` names another program for them, but `check.sh` and `quick.sh`
  ignore it.
- **hev** ("TUN through hev") puts `hev-socks5-tunnel` (MIT) with its licence into the package's `tun` folder. It is built from
  the pinned release archive (`packaging/hev/pin.env`, version and SHA-256):
  ```sh
  scripts/build-hev.sh --fetch /tmp/hev && scripts/build-hev.sh /tmp/hev/hev-socks5-tunnel-2.20.0.tar.xz
  ```
  Details: [packaging/hev](../packaging/hev/README.md) (in Russian). Without it the package builds only with
  `TAILSOCKS_HEV=no`. **Not built on any system but macOS: NOT CHECKED.** On Linux it needs `gcc` and `make`.
- **macOS widgets** (F166, `packaging/macos/widgets`) are built by `scripts/build-widgets.sh` through `xcodebuild`; full
  Xcode is needed, not only the Command Line Tools. The package puts `TailSocksWidgets.appex` into `Contents/PlugIns`,
  `TailSocksIntents.appex` into `Contents/Extensions` and the helper `tailsocks-widgets` into `Contents/MacOS`, and signs
  them ad hoc. Edit the texts in `i18n/*/widget.ftl`, then run `scripts/widget-strings.py` (`--check` only checks). **Without
  a Developer ID** App Groups are unavailable, so the shared folder is
  `~/Library/Application Support/TailSocks/widget/` through a temporary sandbox exception. Whether macOS shows such widgets
  and runs their buttons is **not verified.**

### Per system
- **macOS:** `TailSocks.app` with only an ad hoc signature, no Developer ID and no notarization. A downloaded copy is not
  opened by Gatekeeper right away (right click, Open). macOS 13 or newer. The "Send via TailSocks" item (Services) is
  described in `Info.plist`; macOS finds it in Applications, the build registers nothing. **Not checked in Finder.**
- **Linux:** `4ec148c` was built on Ubuntu 26.04 and opened in demos on Ubuntu, Fedora 45 and Arch, but needs glibc 2.43.
  Now the script prints the needed version and stops if it is newer than 2.35 (Ubuntu 22.04). `TAILSOCKS_GLIBC` sets another
  limit, only for a package that is not given to anyone. It needs `objdump`. **The script has not been run with this check
  yet.** `./menu.sh add` in the package folder adds the app to the user's menu (`.desktop` and icon, no admin rights),
  `./menu.sh remove` removes it. After moving the folder run `add` again. An entry with the same paths is verified only on
  a Mac. For each installed Nautilus, Nemo, Caja, Dolphin and Thunar `add` adds one more file, "Send via TailSocks", and
  `remove` removes all such files. If a file of the same name was not made by the script, `add` changes nothing and names
  it, and `remove` leaves it. After installing another file manager run `add` again. The `linux_menu` test runs the script
  in a temporary folder; **it is not checked in the file managers themselves.**
- **Windows: the script is not verified.** You need Git Bash and Rust with MSVC, and `git config --global core.autocrlf false`
  before cloning (otherwise Git changes the line ends of the patches). Building the tree there is not verified either. You
  can build `build/ts-src` and `build/bin/windows-amd64` on another computer and copy them, symbolic links in `ts-src`
  too. No signature. `wintun.dll` comes from the hev archive (pinned SHA-256) and lies in `tun\bin` next to hev; hev for
  Windows is built only on Windows with clang for MSVC, see [packaging/hev](../packaging/hev/README.md#windows) (in
  Russian). Neither the build nor the first start adds links, a menu item or a "Send" shortcut: only the switches in the
  settings do. Turn them off before deleting the folder.

**"Mount as a disk" on Windows** is a separate program `tailsocks-mount.exe` (`go/cmd/tailsocks-mount`, Go and
[cgofuse](https://github.com/winfsp/cgofuse) without cgo: it loads the WinFsp DLL itself). So it needs neither mingw nor the
WinFsp SDK and can be built on any system. `package.sh` for `windows-amd64` does it by itself; by hand:
```sh
cd go && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false \
  -ldflags "-s -w -H=windowsgui" -o ../build/bin/windows-amd64/tailsocks-mount.exe ./cmd/tailsocks-mount
```
`-H=windowsgui` removes the console window; the program reads the password from standard input and answers with one line
of output. WinFsp is not in the package: the user installs it from winfsp.dev (its licence is in [RELEASE.md](RELEASE.md)).
The file-system logic (`go/internal/davfs`) is tested on any system; **not verified with a real WinFsp.**

The package icon is in `packaging/icon`; a test compares it with the drawing in `icon.rs`. On macOS an `.icns` is made from
it, on Windows `build.rs` adds it with the program name, which has **not been built yet.**

Packages are portable folders in archives, there are no installers. The project licence is in the package as `LICENSE.txt`
and with the other licences. There are no real signatures. How to release a version: [RELEASE.md](RELEASE.md).

## Checks and CI
The development pipeline (what to run when, and what is pushed) is in
[CONTRIBUTING.md](../CONTRIBUTING.md#development-pipeline).

| Script | What it does |
|---|---|
| `scripts/pre-push.sh` | The fast gate, a few minutes: `cargo fmt`, `gofmt`, clippy for all three systems, `go vet` for all three, `cargo test`, `go test -short`. Fails with the `rustup target add ...` line if a target is missing; `--no-cross` skips the other systems' clippy and says `NOT CHECKED`. `--install` / `--uninstall` add or remove it as the git pre-push hook. |
| `scripts/check.sh` | The full check: the same without `-short` (also with the real `tailscaled`, and `-race` except on Windows). It runs on macOS, Linux and Windows (Git Bash). |
| `scripts/vm-check.sh` | `check.sh` on every system this computer can reach (here and in the tart VM `lin`; settings in its header) and the exact steps for the rest. `--host`, `--lin`, `--steps`, `--pre-push`, `--lin-go-only` (only `go vet` and `go test -short` in a VM with little disk; the rest is reported as NOT CHECKED). The VM is reached with `tart exec`, with a cache for `build/` and `target/`, and a disk check that stops before building. Run it before a tag. |
| `scripts/smoke.sh [DIR]` | "It starts": runs each program of a built package with a harmless command (version or help) in a temporary home, in seconds, with no network, account or display. A program a package may leave out is listed as "not in this package"; a missing required one fails. GitHub runs it after `package.sh`. |

New tests: a test that needs a real daemon, the network, many ports or long timing calls `integ.Need(t)`
(`go/internal/integ`). It is skipped under `-short` and runs in `check.sh`.

**Why a Go test can fail on another system.** The usual causes: a path written with `/` where Windows gives `\`; a
program that is not found because the name lacks `.exe`; an exec error that is `ErrNotFound` on one system and
`ErrNotExist` on another; an open file that Windows will not remove or rename; an errno such as `EADDRINUSE` that is
`WSAEADDRINUSE` on Windows; loopback timing that differs between systems and loaded runners. So tests build paths with
`filepath` and `t.TempDir()`, assert in ways that do not depend on the system, and keep system-specific code behind
build tags. A test that needs a daemon, the network or timing calls `integ.Need(t)`.

On GitHub (it only builds; all testing happens on our own computers):
- **`.github/workflows/build.yml`** runs for `v*` tags, for pull requests (also from forks) and by hand. On five systems
  (macOS arm64 and Intel, Windows, Linux x64 and arm64) it builds the pinned daemon and the package, then runs
  `scripts/smoke.sh` on the package to check that each program starts. On a `v*` tag it also drafts the pre-release. It
  runs no tests ([RELEASE.md](RELEASE.md)). It does not run on a push to a branch.
- **`.github/workflows/deep.yml`** runs the full suites (`scripts/check.sh`) on Linux, macOS and Windows, only by hand
  (Actions, "deep") or for a `deep-*` tag. Hosted runners are slow, so some tests may be flaky there; our own computers
  are the real gate.

## Checks on the Windows PC
In Git Bash, with Git for Windows, Go, Rust (MSVC) and Visual Studio Build Tools installed. Once:
```sh
git -c core.autocrlf=false clone https://github.com/bropines/tailsocks-desktop.git && cd tailsocks-desktop
rustup target add aarch64-apple-darwin x86_64-unknown-linux-gnu
scripts/fetch-android.sh
export TAILSOCKS_ANDROID="$PWD/build/android"
scripts/build-daemon.sh
```
Before a push that touches Windows: `scripts/pre-push.sh`. The full `scripts/check.sh` and the leak and TUN tests
are for changes that can affect them (core patches, the layer, proxies, TUN, the guard).
Before a tag, on the release commit:
```sh
export TAILSOCKS_ANDROID="$PWD/build/android"   # rerun fetch-android.sh and build-daemon.sh if patches/core.env changed
scripts/check.sh
scripts/package.sh windows-amd64
```
and in the Ubuntu VM the same (`rustup target add aarch64-apple-darwin x86_64-pc-windows-msvc` once), with
`scripts/package.sh linux-amd64`. `scripts/vm-check.sh --steps` prints these lines for the current commit.
One package's tests: `cd go && go test -count=1 ./internal/<pkg>/...`.

## Go tests on Windows
```sh
scripts/windows-kit.sh
```
The script builds `build/windows-kit` for Windows amd64: the Go tests, `tailscaled.exe`, `tailsocksd.exe` and `run.cmd`.
The kit is only for a disposable VM: without the marker file `run.cmd` does not run the tests. Details are in its
`README.txt`.

## Rust client on Linux
`tests/real.rs` passed on Debian 13 (arm64) three times in a row, as an ordinary user. The test can be pointed at a folder
with `tailsocksd` and `tailscaled` through `TAILSOCKS_BIN`, so the repository is not needed on that machine. For arm64 the
test is built on a Mac statically, without a C compiler. You need the Rust target `aarch64-unknown-linux-musl` (31 MB from
static.rust-lang.org):
```sh
rustup target add aarch64-unknown-linux-musl
```
```sh
CARGO_TARGET_AARCH64_UNKNOWN_LINUX_MUSL_LINKER=rust-lld cargo test --no-run -p tailsocks-backend --test real --target aarch64-unknown-linux-musl
```
```sh
GOOS=linux GOARCH=arm64 scripts/build-layer.sh
```
Copy the test, `tailsocksd` and `tailscaled` to the Linux machine. The `pkill` command (package `procps`) is needed too.
Run from the folder with these files:
```sh
TAILSOCKS_BIN="$PWD" ./real-HASH
```

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `build.sh: something is missing` | Run the printed command, open a new shell (so `PATH` has `~/.cargo/bin`) and run `scripts/build.sh` again. |
| `the commit ... could not be fetched` | No network or no access to github.com (check your proxy settings), or the pinned commit is not public. Or set `TAILSOCKS_ANDROID` to your own clone that has it. |
| `build/android is there but does not have ...` | An old `build/android` from another version: `rm -rf build/android` and run again. |
| `the patch ... does not fit` on Windows | Git changed the line ends. `git config --global core.autocrlf false`, then clone again. |
| `Go ... is older than ... GOTOOLCHAIN=local` | Install the Go of `go/go.mod` or newer, or unset `GOTOOLCHAIN`. |
| `The Rust target ... is missing` | Run the `rustup target add ...` line it prints. |
| `objdump is needed` (Linux) | `sudo apt install binutils` (or the same package of your distribution). |
| `... needs glibc N` (Linux) | The package would not run on older systems. Build on an older distribution, or for your own use only `TAILSOCKS_GLIBC=N`. |
| Out of memory while linking | Lower the load: `CARGO_BUILD_JOBS=1 GOFLAGS=-p=1 scripts/build.sh`, and add swap on a small machine. |
| `xcodebuild does not work` (macOS) | Only for `--full` or `TAILSOCKS_WIDGETS=yes`: install full Xcode and `sudo xcode-select -s /Applications/Xcode.app`, or leave the widgets off. |
| macOS refuses to open the app | The signature is ad hoc: right click, Open (or `xattr -dr com.apple.quarantine TailSocks.app` for your own build). |
