#!/bin/bash
# One command from a fresh clone to a package in build/package:
#
#   scripts/build.sh [--full] [--check] [--help]
#
# 1. checks the tools and, for what is missing, prints the install command for
#    this system (it never runs sudo or installs anything itself);
# 2. fetches the pinned Android repository into build/android (or uses
#    TAILSOCKS_ANDROID, see scripts/fetch-android.sh);
# 3. runs build-daemon.sh (patched tailscaled and our Go programs), then
#    package.sh. The optional parts are OFF for a quick first build:
#    ByeDPI, hev (TUN) and, on macOS, the widgets. --full builds them too.
# 4. --check runs scripts/check.sh at the end.
#
# Safe to run again: finished steps are skipped or redone cheaply.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
cd "$repo"

full=0 check=0
usage() {
  cat << 'USAGE'
Usage: scripts/build.sh [--full] [--check]

  (no flags)  quick build: package without ByeDPI, hev (TUN) and macOS widgets
  --full      also build ByeDPI, hev and (macOS, needs Xcode) the widgets
  --check     run scripts/check.sh (format, clippy, vet, all tests) afterwards
  -h, --help  this text

Environment: TAILSOCKS_ANDROID=PATH uses your own clone of the Android repository
instead of fetching the pinned commit. CARGO_BUILD_JOBS and GOFLAGS=-p=N limit load.
See docs/BUILDING.md.
USAGE
}
for a in "$@"; do
  case "$a" in
    --full) full=1 ;;
    --check) check=1 ;;
    -h | --help) usage; exit 0 ;;
    *) usage >&2; echo "build.sh: unknown argument: $a" >&2; exit 2 ;;
  esac
done

say() { echo "== $*"; }
fail() { echo "build.sh: $*" >&2; exit 1; }

# ---- system ----------------------------------------------------------------
sys=linux
case "$(uname -s)" in
  Darwin) sys=macos ;;
  MINGW* | MSYS* | CYGWIN*) sys=windows ;;
  Linux) sys=linux ;;
  *) fail "unsupported system: $(uname -s)" ;;
esac

# The package manager of this Linux, from /etc/os-release.
pm=""
if [ "$sys" = linux ] && [ -r /etc/os-release ]; then
  ids="$(. /etc/os-release; echo "${ID:-} ${ID_LIKE:-}")"
  for i in $ids; do
    case "$i" in
      debian | ubuntu | linuxmint | pop | raspbian | kali) pm=apt; break ;;
      fedora | rhel | centos | rocky | almalinux | nobara) pm=dnf; break ;;
      arch | manjaro | endeavouros | cachyos) pm=pacman; break ;;
      opensuse* | suse | sles) pm=zypper; break ;;
    esac
  done
fi

# ---- prerequisites ---------------------------------------------------------
missing_sys="" # system packages (names for the package manager)
missing_go=0 missing_rust=0 notes=""
have() { command -v "$1" > /dev/null 2>&1; }
ver_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n 1)" = "$2" ]; } # ver_ge HAVE NEED

# Package names per tool and package manager.
pkg_for() { # tool
  case "$sys:$pm:$1" in
    linux:apt:cc) echo build-essential ;;
    linux:apt:python3) echo python3 ;;
    linux:apt:objdump) echo binutils ;;
    linux:dnf:cc) echo "gcc make" ;;
    linux:dnf:objdump) echo binutils ;;
    linux:pacman:cc) echo base-devel ;;
    linux:pacman:python3) echo python ;;
    linux:pacman:objdump) echo binutils ;;
    linux:zypper:cc) echo "gcc make" ;;
    linux:zypper:objdump) echo binutils ;;
    *) echo "$1" ;;
  esac
}
need_tool() { # tool [command-name]
  have "${2:-$1}" || missing_sys="$missing_sys $(pkg_for "$1")"
}

need_tool git
need_tool curl
need_tool tar
need_tool patch
need_tool python3
case "$sys" in
  linux)
    # cc links the Rust binary and is the C compiler of go test -race and ByeDPI.
    have cc || have gcc || have clang || missing_sys="$missing_sys $(pkg_for cc)"
    need_tool objdump # package.sh asks which glibc the binaries need
    ;;
  macos)
    xcode-select -p > /dev/null 2>&1 || missing_sys="$missing_sys xcode-clt"
    ;;
  windows)
    have cl || have link || notes="$notes
  - Visual Studio Build Tools (C++ workload) are needed to link Rust for Windows; the linker was not found in PATH.
    If they are installed, run this script from a Git Bash started in the same way as usual (rustc finds MSVC by itself)."
    [ "$(git config --get core.autocrlf || true)" != true ] ||
      fail "git has core.autocrlf=true: it rewrites the line ends of the patches and they stop fitting. Run: git config --global core.autocrlf false, then clone again (or: git rm -rf --cached . && git reset --hard)"
    ;;
esac
# On a Linux GUI nothing is linked at build time: X11, Wayland and the tray are opened at run time.

gomin="$(awk '$1 == "go" { print $2 }' go/go.mod)"
if ! have go; then
  missing_go=1
else
  # Go 1.21+ downloads the exact toolchain of go.mod by itself (GOTOOLCHAIN=auto).
  gohave="$(go version | sed -n 's/.* go\([0-9][0-9.]*\).*/\1/p')"
  [ -n "$gohave" ] && ver_ge "$gohave" 1.21 || missing_go=1
  if [ "$missing_go" = 0 ] && [ "${GOTOOLCHAIN:-auto}" = local ] && ! ver_ge "$gohave" "$gomin"; then
    fail "Go $gohave is older than $gomin from go/go.mod and GOTOOLCHAIN=local forbids downloading it. Install Go $gomin or newer from https://go.dev/dl/ or unset GOTOOLCHAIN"
  fi
fi

rustmin=""
if [ -f .github/workflows/build.yml ]; then
  rustmin="$(sed -n "s/^ *RUSTUP_TOOLCHAIN: *'\{0,1\}\([0-9][0-9.]*\)'\{0,1\} *$/\1/p" .github/workflows/build.yml | head -n 1)"
fi
if ! have cargo || ! have rustc; then
  missing_rust=1
elif [ -n "$rustmin" ]; then
  rhave="$(rustc --version | sed -n 's/^rustc \([0-9][0-9.]*\).*/\1/p')"
  if ! ver_ge "$rhave" "$rustmin"; then
    notes="$notes
  - Rust $rhave is older than $rustmin, the version the project is tested with. Update it: rustup update stable  (or: rustup toolchain install $rustmin)"
    missing_rust=2
  fi
fi

# What to type, for this system.
install_lines=""
add() { install_lines="$install_lines
  $*"; }
if [ -n "$missing_sys" ]; then
  case "$sys:$pm" in
    macos:*) add "xcode-select --install   # then run this script again" ;;
    linux:apt) add "sudo apt update && sudo apt install -y$missing_sys" ;;
    linux:dnf) add "sudo dnf install -y$missing_sys" ;;
    linux:pacman) add "sudo pacman -S --needed$missing_sys" ;;
    linux:zypper) add "sudo zypper install -y$missing_sys" ;;
    linux:*) add "install these with your package manager:$missing_sys   (a C compiler, git, curl, tar, patch, python3, binutils)" ;;
    windows:*) add "winget install Git.Git Python.Python.3.12   # Git for Windows has curl, tar and patch" ;;
  esac
fi
if [ "$missing_go" = 1 ]; then
  case "$sys:$pm" in
    macos:*) add "brew install go   # or https://go.dev/dl/ (Go 1.21 or newer, it fetches $gomin by itself)" ;;
    windows:*) add "winget install GoLang.Go   # or: choco install golang" ;;
    *) add "Go 1.21 or newer from https://go.dev/dl/ (distribution packages are often too old); it fetches $gomin by itself" ;;
  esac
fi
if [ "$missing_rust" = 1 ]; then
  case "$sys" in
    windows)
      add "winget install Rustlang.Rustup   # or: choco install rustup.install"
      add "winget install Microsoft.VisualStudio.2022.BuildTools --override \"--wait --quiet --add Microsoft.VisualStudio.Workload.VCTools\"   # or: choco install visualstudio2022buildtools visualstudio2022-workload-vctools"
      ;;
    *) add "curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh   # then open a new shell, or: . \"\$HOME/.cargo/env\"" ;;
  esac
fi
if [ -n "$install_lines$notes" ]; then
  {
    echo "build.sh: something is missing. Run this, then run scripts/build.sh again:"
    [ -z "$install_lines" ] || echo "$install_lines"
    [ -z "$notes" ] || echo "$notes"
    echo
    echo "This script never installs anything and never uses sudo."
  } >&2
  exit 1
fi
say "tools: ok (Go $(go version | sed -n 's/.* go\([0-9.]*\).*/\1/p'), $(rustc --version | cut -d' ' -f1-2))"

# ---- the Android repository (the patches of tailscaled) --------------------
# shellcheck disable=SC1091
. patches/core.env
if [ -z "${TAILSOCKS_ANDROID:-}" ]; then
  if [ -d build/android ]; then
    git -C build/android cat-file -e "$ANDROID_COMMIT^{commit}" 2> /dev/null ||
      fail "build/android is there but does not have $ANDROID_COMMIT. Remove it (rm -rf build/android) and run again"
  else
    say "fetching the Android repository at the pinned commit (small, needs the network)"
    scripts/fetch-android.sh
  fi
  export TAILSOCKS_ANDROID="$repo/build/android"
else
  say "using TAILSOCKS_ANDROID=$TAILSOCKS_ANDROID"
fi

# ---- build -----------------------------------------------------------------
host="$(go env GOHOSTOS)-$(go env GOHOSTARCH)"
say "the patched tailscaled and our Go programs (first time: several minutes)"
scripts/build-daemon.sh

if [ "$full" = 1 ]; then
  export TAILSOCKS_BYEDPI="${TAILSOCKS_BYEDPI:-yes}" TAILSOCKS_HEV="${TAILSOCKS_HEV:-yes}"
  export TAILSOCKS_WIDGETS="${TAILSOCKS_WIDGETS:-yes}"
  mkdir -p build/downloads
  if [ "$TAILSOCKS_BYEDPI" = yes ]; then
    say "ByeDPI"
    # shellcheck disable=SC1091
    . packaging/byedpi/pin.env
    src=build/downloads/byedpi-source.tar.gz
    if [ ! -f "$src" ]; then
      clone=build/downloads/byedpi-clone
      rm -rf "$clone"
      git init -q "$clone"
      git -C "$clone" fetch -q --no-tags --depth 1 "$BYEDPI_REPO" "$BYEDPI_COMMIT" ||
        fail "could not fetch ByeDPI $BYEDPI_COMMIT from $BYEDPI_REPO (network?)"
      git -C "$clone" update-ref refs/heads/pinned FETCH_HEAD
      scripts/byedpi-source.sh "$clone" "$src" > /dev/null
      rm -rf "$clone"
    fi
    scripts/build-byedpi.sh "$src"
  fi
  if [ "$TAILSOCKS_HEV" = yes ]; then
    say "hev-socks5-tunnel (TUN)"
    # shellcheck disable=SC1091
    . packaging/hev/pin.env
    hevsrc="build/downloads/hev-socks5-tunnel-$HEV_VERSION.tar.xz"
    [ -f "$hevsrc" ] || scripts/build-hev.sh --fetch build/downloads > /dev/null
    scripts/build-hev.sh "$hevsrc"
  fi
else
  export TAILSOCKS_BYEDPI="${TAILSOCKS_BYEDPI:-no}" TAILSOCKS_HEV="${TAILSOCKS_HEV:-no}"
  export TAILSOCKS_WIDGETS="${TAILSOCKS_WIDGETS:-no}"
fi
say "package (ByeDPI: $TAILSOCKS_BYEDPI, hev: $TAILSOCKS_HEV, widgets: $TAILSOCKS_WIDGETS)"
scripts/package.sh

if [ "$check" = 1 ]; then
  if have rustup; then
    say "Rust targets for the cross-checks"
    rustup target add x86_64-pc-windows-msvc x86_64-unknown-linux-gnu aarch64-apple-darwin > /dev/null
  fi
  say "scripts/check.sh"
  scripts/check.sh
fi

# ---- result ----------------------------------------------------------------
pkgdir="$(find build/package -mindepth 1 -maxdepth 1 -type d -name "*$host*" 2> /dev/null | head -n 1 || true)"
[ -n "$pkgdir" ] || pkgdir="$(find build/package -mindepth 1 -maxdepth 1 -type d 2> /dev/null | head -n 1 || true)"
echo
echo "Done. The package is in: $repo/${pkgdir:-build/package}"
exe="$(find "${pkgdir:-build/package}" -name 'tailsocks-desktop*' -type f -perm -u+x 2> /dev/null | head -n 1 || true)"
case "$sys" in
  macos) echo "Run it:   open \"$repo/${pkgdir:-build/package}/TailSocks.app\"   (ad hoc signed: the first time use right click > Open)" ;;
  *) echo "Run it:   ${exe:+$repo/}${exe:-the tailsocks-desktop file in that folder}   (Linux: ./menu.sh add in the folder adds it to the app menu)" ;;
esac
echo "Try it with invented accounts (no sign-in):  cargo run -p tailsocks-app -- --demo"
