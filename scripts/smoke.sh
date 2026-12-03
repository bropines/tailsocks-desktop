#!/bin/bash
# "It starts": runs each program of a built package with a harmless command
# (version or help), a few seconds in all. It needs no network, no account and
# no display, and it never touches the user's own data: HOME and the data
# folders point into a temporary folder. It is what the build workflow runs
# after scripts/package.sh on every system; anyone can run it on a package too.
#
#   scripts/smoke.sh [DIR]
#
# DIR is a package folder (build/package/TailSocks-VERSION-OS-ARCH), or the
# folder that holds the programs (TailSocks.app/Contents/MacOS on macOS). The
# default is the newest package of this computer's system in build/package.
#
# One line per program: OK, FAILED (with its output), or "not in this package"
# for the parts that a package may leave out (ByeDPI, the macOS widgets, the
# Windows disk helper). A program that must be there and is not is a failure.
# The exit code is 0 only if nothing failed.
#
# tailsocks-desktop --version stops before any window or backend starts. The
# Windows build has no console, so there only its exit code is checked.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 2

fail() { echo "smoke.sh: $*" >&2; exit 2; }

# --- where the programs are
dir="${1:-}"
if [ -z "$dir" ]; then
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    MINGW* | MSYS* | CYGWIN*) os=windows ;;
    *) fail "unknown system $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    arm64 | aarch64) arch=arm64 ;;
    x86_64 | AMD64 | amd64) arch=amd64 ;;
    *) fail "unknown processor $(uname -m)" ;;
  esac
  for d in build/package/TailSocks-*-"$os-$arch"; do [ ! -d "$d" ] || dir="$d"; done
  [ -n "$dir" ] || fail "no package for $os-$arch in build/package; run scripts/package.sh first, or give a DIR"
fi
[ -d "$dir" ] || fail "$dir is not a folder"
[ ! -d "$dir/TailSocks.app/Contents/MacOS" ] || dir="$dir/TailSocks.app/Contents/MacOS"

ext=""
[ ! -f "$dir/tailsocksd.exe" ] || ext=.exe
[ -f "$dir/tailsocksd$ext" ] || fail "$dir has no tailsocksd$ext: not a package folder"

# The version that every program of the package must report, if this is a
# checkout (the package is made from its Cargo.toml).
want=""
[ ! -f Cargo.toml ] || want="$(sed -n 's/^version = "\(.*\)"/\1/p' Cargo.toml | head -n 1)"

# --- a harmless world
tmp="$(mktemp -d "${TMPDIR:-/tmp}/tailsocks-smoke.XXXXXX")" || fail "no temporary folder"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/home" "$tmp/data" "$tmp/state" "$tmp/cache" "$tmp/appdata"
export HOME="$tmp/home" USERPROFILE="$tmp/home" APPDATA="$tmp/appdata" LOCALAPPDATA="$tmp/appdata"
export XDG_CONFIG_HOME="$tmp/data" XDG_DATA_HOME="$tmp/data" XDG_STATE_HOME="$tmp/state" XDG_CACHE_HOME="$tmp/cache"
export XDG_RUNTIME_DIR="$tmp/state"
unset DISPLAY WAYLAND_DISPLAY TAILSOCKS_BIN TAILSOCKS_TAILSCALED TAILSOCKS_CIADPI

limit="${SMOKE_TIMEOUT:-20}"
run_limited() { # seconds command...: exit code 124 if it ran too long
  local s="$1"
  shift
  # GNU timeout only: Windows has an unrelated timeout.exe that is not it.
  if command -v timeout > /dev/null && timeout --version 2> /dev/null | grep -q GNU; then
    timeout "$s" "$@"
  elif command -v gtimeout > /dev/null; then
    gtimeout "$s" "$@"
  elif command -v perl > /dev/null; then
    perl -e 'my $s = shift; my $pid = fork(); if (!$pid) { exec @ARGV or exit 127 } local $SIG{ALRM} = sub { kill "KILL", $pid; waitpid($pid, 0); exit 124 }; alarm $s; waitpid($pid, 0); exit($? >> 8)' "$s" "$@"
  else
    "$@"
  fi
}

ok=0 bad=0 absent=0
# check NAME REQUIRED(yes|no) EXPECTED_EXIT EXPECTED_TEXT(empty: not checked) COMMAND-ARGS...
check() {
  local name="$1" required="$2" code_want="$3" text="$4" out code
  shift 4
  if [ ! -f "$dir/$name$ext" ]; then
    if [ "$required" = yes ]; then
      echo "FAILED  $name: missing from $dir"
      bad=$((bad + 1))
    else
      echo "-       $name: not in this package"
      absent=$((absent + 1))
    fi
    return
  fi
  out="$(run_limited "$limit" "$dir/$name$ext" "$@" < /dev/null 2>&1)"
  code=$?
  if [ "$code" = 124 ]; then
    echo "FAILED  $name $*: no end after ${limit}s"
    bad=$((bad + 1))
  elif [ "$code" != "$code_want" ]; then
    echo "FAILED  $name $*: exit $code, expected $code_want"
    echo "$out" | head -n 8 | sed 's/^/        /'
    bad=$((bad + 1))
  elif [ -n "$text" ] && ! grep -qF -- "$text" <<< "$out"; then
    echo "FAILED  $name $*: the output has no \"$text\""
    echo "$out" | head -n 8 | sed 's/^/        /'
    bad=$((bad + 1))
  else
    echo "OK      $name $*: $(echo "$out" | head -n 1)"
    ok=$((ok + 1))
  fi
}

echo "smoke.sh: $dir"
# tailsocksd: -print-build reads no data folder; the temporary one is for safety.
check tailsocksd yes 0 "\"version\":\"$want" -print-build -root "$tmp/data/layer"
check tailscaled yes 0 "long version: " --version
check tailscale yes 0 "long version: " version
check tailsocks yes 0 "tailsocks $want" --version
# It is only for the app to start, and says so, with exit 1.
check tailsocks-cat yes 1 "only TailSocks starts this program" --help
# On Windows the app has no console: the exit code only.
if [ -n "$ext" ]; then
  check tailsocks-desktop yes 0 "" --version
else
  check tailsocks-desktop yes 0 "tailsocks-desktop $want" --version
fi
check ciadpi no 0 "" --version
# Present or not, nothing else runs: the widgets helper belongs to the macOS
# extensions, the disk helper opens a window of its own on Windows.
for p in tailsocks-widgets tailsocks-mount; do
  if [ -f "$dir/$p$ext" ]; then
    echo "OK      $p: present, not started"
    ok=$((ok + 1))
  else
    echo "-       $p: not in this package"
    absent=$((absent + 1))
  fi
done

echo ""
if [ "$bad" = 0 ]; then
  echo "smoke.sh: PASSED: $ok ok, $absent not in this package"
  exit 0
fi
echo "smoke.sh: FAILED: $bad failed, $ok ok, $absent not in this package" >&2
exit 1
