#!/bin/bash
# The full check on every system this computer can reach, and the exact steps
# for the rest. Run it on the release commit before a tag (docs/RELEASE.md).
#
#   scripts/vm-check.sh             macOS: check.sh here and in the tart VM "lin"
#                                   (Linux arm64); Linux and Windows: check.sh here.
#                                   The steps for the other systems are printed.
#   scripts/vm-check.sh --host      only this computer
#   scripts/vm-check.sh --lin       only the tart Linux VM
#   scripts/vm-check.sh --steps     only print the manual steps (works on any system)
#   scripts/vm-check.sh --pre-push  run scripts/pre-push.sh instead of check.sh
#                                   everywhere: a quick pass to see that the VM works
#   scripts/vm-check.sh --lin-go-only  in the VM only go vet and go test -short (partial)
#
# Only the committed HEAD is tested in the VM (git archive); the script warns if
# the working tree is dirty. Every system ends as PASSED, FAILED or
# NOT CHECKED (manual): nothing that did not run is reported as passed.
# The exit code is 1 if anything that ran failed, 3 if nothing failed but a
# requested part was NOT CHECKED (VM too small, partial run), otherwise 0.
#
# The lin part talks to the VM with `tart exec` (no ssh, no keys, no password),
# which runs as the VM's own user. It is set with the environment:
#   VM_CHECK_LIN            name of the tart VM (default lin)
#   VM_CHECK_LIN_DIR        folder in the VM, relative to its home (default
#                           vm-check). src/ is made fresh from HEAD each time;
#                           cache/ keeps build/ (the patched tailscaled, rebuilt
#                           only when patches/, core.env or the build scripts
#                           changed: a stored hash) and target/ between runs
#   VM_CHECK_LIN_SEED       a folder in the VM with a project checkout that
#                           already has build/: copied into an empty cache if
#                           its patches are the same as in HEAD (default: none)
#   VM_CHECK_LIN_PATH       put in front of PATH in the VM (default
#                           $HOME/go/bin:$HOME/.cargo/bin:/usr/local/go/bin)
#   VM_CHECK_LIN_TMP        TMPDIR and GOTMPDIR in the VM (default $HOME/citmp;
#                           /tmp of a small VM is a tmpfs that fills up). It is
#                           emptied afterwards
#   VM_CHECK_LIN_MIN_FREE_MB  free disk the VM needs: 3000 (800 with
#                           --lin-go-only); with less the check stops before
#                           it builds anything and reports NOT CHECKED
#   VM_CHECK_LIN_ARGS       arguments for the script in the VM (for example
#                           --no-cross for pre-push.sh)
#   VM_CHECK_LIN_TRANSPORT  exec (default) or ssh; ssh needs sshd and a key and
#                           uses VM_CHECK_LIN_USER (default admin) and
#                           VM_CHECK_LIN_SSH (more options for ssh)
# The VM needs git, a C compiler, tar, bash, Go and Rust (the targets
# aarch64-apple-darwin and x86_64-pc-windows-msvc, unless --no-cross is given).
# It is started headless if it is not running, and stopped afterwards only if
# this script started it.
#
# --lin-go-only runs only `go vet` and `go test -short` in the VM, for a VM
# without room for the Rust build. The result is then PASSED (Go only) and the
# Rust part is NOT CHECKED; the exit code is 3, not 0, as for every NOT CHECKED
# part of what was asked for.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 2

do_host=auto do_lin=auto steps_only=0 script=check.sh lin_go_only=0
for a in "$@"; do
  case "$a" in
    --host) do_host=1; [ "$do_lin" != auto ] || do_lin=0 ;;
    --lin) do_lin=1; [ "$do_host" != auto ] || do_host=0 ;;
    --steps) steps_only=1 ;;
    --pre-push) script=pre-push.sh ;;
    --lin-go-only) lin_go_only=1 ;;
    -h | --help) awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; exit 0 ;;
    *) echo "vm-check.sh: unknown option $a (see --help)" >&2; exit 2 ;;
  esac
done

uname_s="$(uname -s)"
case "$uname_s" in
  Darwin) host=macos ;;
  Linux) host=linux ;;
  MINGW* | MSYS* | CYGWIN*) host=windows ;;
  *) host="$uname_s" ;;
esac
[ "$do_host" != auto ] || do_host=1
[ "$do_lin" != auto ] || { [ "$host" = macos ] && do_lin=1 || do_lin=0; }
[ "$do_lin" = 0 ] || [ "$host" = macos ] || { echo "vm-check.sh: --lin needs a Mac with tart" >&2; exit 2; }

results=""
add() { results="$results
  $1: $2"; }
failed=0 incomplete=0
sha() { if command -v sha256sum > /dev/null; then sha256sum; else shasum -a 256; fi; }

print_steps() {
  local commit url
  commit="$(git rev-parse HEAD 2> /dev/null || echo COMMIT)"
  url="$(git remote get-url origin 2> /dev/null || echo REPOSITORY_URL)"
  cat <<STEPS

Manual steps (commit $commit).
The commit must be on the remote (push the branch once, or use a bundle:
  git bundle create tailsocks.bundle HEAD   and on the other side
  git fetch tailsocks.bundle HEAD && git checkout --detach FETCH_HEAD).

--- Windows PC: Windows 11 host or VM, in Git Bash
# once: Git for Windows, Go, Rust (MSVC), Visual Studio Build Tools
git -c core.autocrlf=false clone $url tailsocks-desktop && cd tailsocks-desktop
rustup target add aarch64-apple-darwin x86_64-unknown-linux-gnu
# every time
cd tailsocks-desktop && git fetch origin && git checkout --detach $commit
[ -d build/android ] || scripts/fetch-android.sh       # rm -rf build/android first if patches/core.env changed
export TAILSOCKS_ANDROID="\$PWD/build/android"
scripts/build-daemon.sh                                # when patches/ or the pin changed
scripts/$script
scripts/package.sh windows-amd64

--- Ubuntu VM on the Windows PC (x86_64), in a terminal
# once: sudo apt install -y build-essential git curl patch python3 binutils; Go and Rust as in docs/BUILDING.md
git clone $url tailsocks-desktop && cd tailsocks-desktop
rustup target add aarch64-apple-darwin x86_64-pc-windows-msvc
# every time
cd tailsocks-desktop && git fetch origin && git checkout --detach $commit
[ -d build/android ] || scripts/fetch-android.sh
export TAILSOCKS_ANDROID="\$PWD/build/android"
scripts/build-daemon.sh
scripts/$script
scripts/package.sh linux-amd64
STEPS
  if [ "$host" != macos ]; then
    cat <<STEPS

--- macOS (Apple silicon), in a terminal
cd tailsocks-desktop && git fetch origin && git checkout --detach $commit
scripts/$script
scripts/package.sh darwin-arm64
STEPS
  fi
}

if [ "$steps_only" = 1 ]; then
  print_steps
  exit 0
fi

# --- this computer
if [ "$do_host" = 1 ]; then
  echo "=== $host: scripts/$script"
  if scripts/"$script"; then add "$host (this computer)" PASSED; else add "$host (this computer)" FAILED; failed=1; fi
fi

# --- the tart Linux VM
vm_fail() { echo "vm-check.sh: lin: $*" >&2; add "linux arm64 (tart VM)" "FAILED ($*)"; failed=1; }
check_lin() {
  local vm="${VM_CHECK_LIN:-lin}" via="${VM_CHECK_LIN_TRANSPORT:-exec}" dir="${VM_CHECK_LIN_DIR:-vm-check}"
  local user="${VM_CHECK_LIN_USER:-admin}" started="" tartpid="" ip="" log key t0 code
  command -v tart > /dev/null || { vm_fail "tart is not installed (brew install cirruslabs/cli/tart)"; return; }
  grep -qx "$vm" <<< "$(tart list 2> /dev/null | awk '{print $2}')" || { vm_fail "there is no tart VM named $vm (set VM_CHECK_LIN)"; return; }
  case "$via" in exec | ssh) ;; *) vm_fail "VM_CHECK_LIN_TRANSPORT must be exec or ssh"; return ;; esac
  if [ -n "$(git status --porcelain)" ]; then
    echo "WARNING: the working tree is dirty. Uncommitted changes are NOT tested in the VM, only HEAD $(git rev-parse --short HEAD)." >&2
  fi
  t0="$(date +%s)"
  log="$(mktemp "${TMPDIR:-/tmp}/vm-check-tart.XXXXXX")"
  if ! tart list 2> /dev/null | awk -v vm="$vm" '$2 == vm && $NF == "running" { f = 1 } END { exit !f }'; then
    echo "=== starting the VM $vm headless (log $log)"
    tart run --no-graphics "$vm" > "$log" 2>&1 &
    tartpid=$!
    started=1
  fi
  stop_vm() {
    [ -z "$started" ] || { echo "=== stopping the VM $vm"; tart stop "$vm" > /dev/null 2>&1; wait "$tartpid" 2> /dev/null; started=""; }
  }
  trap 'stop_vm; exit 130' INT TERM
  # vmx COMMAND: run a shell command line in the VM, in its user's home folder
  # (tart exec starts elsewhere); standard input goes on.
  # shellcheck disable=SC2206
  local sshopts=(-o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR ${VM_CHECK_LIN_SSH:-})
  vmx() {
    # shellcheck disable=SC2029
    if [ "$via" = exec ]; then tart exec -i "$vm" sh -c "cd \"\$HOME\" && $1"; else ssh "${sshopts[@]}" "$user@$ip" "$1"; fi
  }
  if [ "$via" = ssh ]; then
    for _ in $(seq 1 60); do
      ip="$(tart ip "$vm" 2> /dev/null || true)"
      [ -z "$ip" ] || break
      sleep 3
    done
    [ -n "$ip" ] || { stop_vm; vm_fail "the VM $vm has no IP address after 3 minutes"; return; }
  fi
  local up=""
  for _ in $(seq 1 60); do
    if vmx true < /dev/null > /dev/null 2> "$log.up"; then up=1; break; fi
    sleep 3
  done
  [ -n "$up" ] || { local why; why="$(head -n 3 "$log.up")"; stop_vm; vm_fail "the VM $vm does not answer ($via: $why)"; return; }
  echo "=== the VM is up after $(($(date +%s) - t0))s"

  # What changes the patched daemon, so build/ is rebuilt only when it must be.
  key="$(git ls-tree -r HEAD patches go/go.mod scripts/prepare-tree.sh scripts/fetch-android.sh scripts/build-daemon.sh scripts/build-core.sh scripts/build-tags.sh scripts/core-lib.sh | sha | cut -d' ' -f1)"
  echo "=== copying HEAD $(git rev-parse --short HEAD) to the VM, $dir/src"
  # $dir is relative to the user's home. The remote script is quoted: nothing is expanded here.
  # shellcheck disable=SC2016
  local prep='set -e; d="$1"; rm -rf "$d/src"; mkdir -p "$d/src" "$d/cache/build" "$d/cache/target"; cd "$d/src"; tar -x; ln -s ../cache/build build; ln -s ../cache/target target'
  git archive HEAD | vmx "bash -c $(printf '%q' "$prep") _ $(printf '%q' "$dir")" || {
    stop_vm; vm_fail "could not copy the commit to the VM"; return; }

  local mode=full minfree="${VM_CHECK_LIN_MIN_FREE_MB:-}"
  [ "$lin_go_only" = 0 ] || mode=go
  [ -n "$minfree" ] || { [ "$mode" = go ] && minfree=800 || minfree=3000; }
  echo "=== running scripts/$script in the VM ($mode)"
  # The remote script is the heredoc below. Its exit codes: 97 the VM is not
  # set up, 98 too little disk (nothing was built).
  vmx "bash -s -- $(printf '%q ' "$dir" "$key" "$script" "$mode" "$minfree" "${VM_CHECK_LIN_TMP:-\$HOME/citmp}" "${VM_CHECK_LIN_PATH:-\$HOME/go/bin:\$HOME/.cargo/bin:/usr/local/go/bin}" "${VM_CHECK_LIN_SEED:-}" "${VM_CHECK_LIN_ARGS:-}")" <<'REMOTE'
set -euo pipefail
d="$1" key="$2" script="$3" mode="$4" minfree="$5" tmp="$6" extra="$7" seed="$8" args="$9"
eval "tmp=$tmp extra=$extra seed=$seed"
export PATH="$extra:$PATH" TMPDIR="$tmp" GOTMPDIR="$tmp"
# The VM's /tmp may be small: our own temporary files go in $tmp, emptied at the end.
mkdir -p "$tmp"
trap 'find "$tmp" -mindepth 1 -delete 2> /dev/null || true' EXIT
for c in git cc tar go; do
  command -v "$c" > /dev/null || { echo "vm-check.sh (VM): $c is missing in the VM" >&2; exit 97; }
done
if [ "$mode" = full ]; then
  for c in cargo rustc rustup; do
    command -v "$c" > /dev/null || { echo "vm-check.sh (VM): $c is missing in the VM" >&2; exit 97; }
  done
fi
free="$(df -Pm "$HOME" | awk 'NR == 2 { print $4 }')"
echo "VM disk: ${free} MB free, $minfree MB needed ($mode)"
if [ "$free" -lt "$minfree" ]; then
  echo "vm-check.sh (VM): only ${free} MB free on the VM disk, $minfree MB needed. Free some space in the VM, or use --lin-go-only, or set VM_CHECK_LIN_MIN_FREE_MB" >&2
  exit 98
fi
cd "$d/src"
if [ "$mode" = full ] && [[ " $args " != *" --no-cross "* ]]; then
  for t in aarch64-apple-darwin x86_64-pc-windows-msvc; do
    [ -d "$(rustc --print target-libdir --target "$t")" ] || { echo "vm-check.sh (VM): run in the VM: rustup target add $t (or give --no-cross through VM_CHECK_LIN_ARGS)" >&2; exit 97; }
  done
fi
# An empty cache may start from a checkout of the VM that has the same patches.
if [ ! -f build/ts-src/go.mod ] && [ -n "$seed" ] && [ -f "$seed/build/ts-src/go.mod" ] && diff -r "$seed/patches" patches > /dev/null 2>&1; then
  echo "=== the cache starts from $seed/build"
  cp -a "$seed/build/." build/
  echo "$key" > build/.key
fi
if [ ! -f build/.key ] || [ "$(cat build/.key)" != "$key" ] || [ ! -f build/ts-src/go.mod ]; then
  echo "=== the VM has no current patched tailscaled: building it"
  rm -rf build/ts-src build/bin build/android build/.key
  scripts/fetch-android.sh < /dev/null
  TAILSOCKS_ANDROID="$PWD/build/android" scripts/build-daemon.sh < /dev/null
  echo "$key" > build/.key
fi
export TAILSOCKS_ANDROID="$PWD/build/android"
if [ "$mode" = go ]; then
  cd go
  echo "=== go vet"
  go vet ./... < /dev/null
  echo "=== go test -short"
  go test -short -count=1 ./... < /dev/null
  exit 0
fi
# shellcheck disable=SC2086
exec scripts/"$script" $args < /dev/null
REMOTE
  code=$?
  echo "=== the VM part took $(($(date +%s) - t0))s"
  stop_vm
  trap - INT TERM
  case "$code" in
    0)
      if [ "$mode" = go ]; then
        add "linux arm64 (tart VM)" "PASSED (go vet and go test -short only; the Rust part and scripts/$script NOT CHECKED)"
        incomplete=1
      else
        add "linux arm64 (tart VM)" PASSED
      fi ;;
    97) add "linux arm64 (tart VM)" "FAILED (the VM is not set up, see above)"; failed=1 ;;
    98) add "linux arm64 (tart VM)" "NOT CHECKED (too little disk in the VM, see above)"; incomplete=1 ;;
    *) add "linux arm64 (tart VM)" "FAILED (exit $code)"; failed=1 ;;
  esac
}
if [ "$do_lin" = 1 ]; then check_lin; fi

# --- the rest
[ "$do_lin" = 1 ] || [ "$host" != macos ] || add "linux arm64 (tart VM)" "NOT CHECKED (not requested)"
add "windows 11 (the Windows PC)" "NOT CHECKED (manual)"
add "ubuntu x86_64 (VM on the Windows PC)" "NOT CHECKED (manual)"
[ "$host" = macos ] || add "macos" "NOT CHECKED (manual)"

print_steps
echo ""
echo "=== vm-check.sh summary (scripts/$script)$results"
if [ "$failed" != 0 ]; then
  echo "FAILED: something that ran did not pass."
  exit 1
fi
if [ "$incomplete" != 0 ]; then
  echo "Everything that ran passed, but a requested part is NOT CHECKED (see above)."
  exit 3
fi
echo "Everything that ran passed. The NOT CHECKED systems need the manual steps above."
