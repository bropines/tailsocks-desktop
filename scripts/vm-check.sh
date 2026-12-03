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
#
# Only the committed HEAD is tested in the VM (git archive); the script warns if
# the working tree is dirty. Every system ends as PASSED, FAILED or
# NOT CHECKED (manual): nothing that did not run is reported as passed.
# The exit code is not 0 if anything that ran failed.
#
# The lin part is set with the environment:
#   VM_CHECK_LIN       name of the tart VM (default lin)
#   VM_CHECK_LIN_USER  ssh user in it (default admin); log in with a key
#   VM_CHECK_LIN_DIR   folder in the VM, default ~/vm-check. src/ is made fresh
#                      from HEAD each time, cache/ keeps build/ (patched
#                      tailscaled) and target/ between runs
#   VM_CHECK_LIN_SSH   more options for ssh
# The VM needs sshd, a key for the user, git, a C compiler, tar, Go (in
# /usr/local/go/bin or on PATH) and Rust (in ~/.cargo/bin) with the targets
# aarch64-apple-darwin and x86_64-pc-windows-msvc. It is started headless if it
# is not running, and stopped afterwards only if this script started it.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 2

do_host=auto do_lin=auto steps_only=0 script=check.sh
for a in "$@"; do
  case "$a" in
    --host) do_host=1; [ "$do_lin" != auto ] || do_lin=0 ;;
    --lin) do_lin=1; [ "$do_host" != auto ] || do_host=0 ;;
    --steps) steps_only=1 ;;
    --pre-push) script=pre-push.sh ;;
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
failed=0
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
  local vm="${VM_CHECK_LIN:-lin}" user="${VM_CHECK_LIN_USER:-admin}" dir="${VM_CHECK_LIN_DIR:-vm-check}"
  local started="" tartpid="" ip="" key log
  command -v tart > /dev/null || { vm_fail "tart is not installed (brew install cirruslabs/cli/tart)"; return; }
  grep -qx "$vm" <<< "$(tart list 2> /dev/null | awk '{print $2}')" || { vm_fail "there is no tart VM named $vm (set VM_CHECK_LIN)"; return; }
  if [ -n "$(git status --porcelain)" ]; then
    echo "WARNING: the working tree is dirty. Uncommitted changes are NOT tested in the VM, only HEAD $(git rev-parse --short HEAD)." >&2
  fi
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
  for _ in $(seq 1 60); do
    ip="$(tart ip "$vm" 2> /dev/null || true)"
    [ -z "$ip" ] || break
    sleep 3
  done
  [ -n "$ip" ] || { stop_vm; vm_fail "the VM $vm has no IP address after 3 minutes"; return; }
  # The VM is local and its address changes, so its host key is not remembered.
  # shellcheck disable=SC2206
  local sshopts=(-o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR ${VM_CHECK_LIN_SSH:-})
  for _ in $(seq 1 40); do
    ssh "${sshopts[@]}" "$user@$ip" true 2> /dev/null && break
    sleep 3
  done
  ssh "${sshopts[@]}" "$user@$ip" true 2> "$log.ssh" || { local why; why="$(cat "$log.ssh")"; stop_vm; vm_fail "ssh $user@$ip failed ($why). Set up sshd and a key for the user, see the header of this script"; return; }

  # What changes the patched daemon, so build/ is rebuilt only when it must be.
  key="$(git ls-tree -r HEAD patches go/go.mod scripts/prepare-tree.sh scripts/fetch-android.sh scripts/build-daemon.sh scripts/build-core.sh scripts/build-tags.sh scripts/core-lib.sh | sha | cut -d' ' -f1)"
  echo "=== copying HEAD $(git rev-parse --short HEAD) to $user@$ip:$dir/src"
  # $dir is relative to the user's home. The remote script is quoted: nothing is expanded here.
  # shellcheck disable=SC2016
  prep='set -e; d="$1"; rm -rf "$d/src"; mkdir -p "$d/src" "$d/cache/build" "$d/cache/target"; cd "$d/src"; tar -x; ln -s ../cache/build build; ln -s ../cache/target target'
  git archive HEAD | ssh "${sshopts[@]}" "$user@$ip" "bash -c $(printf '%q' "$prep") _ $(printf '%q' "$dir")" || {
    stop_vm; vm_fail "could not copy the commit to the VM"; return; }

  echo "=== running scripts/$script in the VM"
  ssh "${sshopts[@]}" "$user@$ip" "bash -s -- $(printf '%q ' "$dir" "$key" "$script")" <<'REMOTE'
set -euo pipefail
d="$1" key="$2" script="$3"
export PATH="$HOME/.cargo/bin:/usr/local/go/bin:$PATH"
for c in git cc tar go cargo rustc rustup; do
  command -v "$c" > /dev/null || { echo "vm-check.sh (VM): $c is missing in the VM" >&2; exit 97; }
done
cd "$d/src"
for t in aarch64-apple-darwin x86_64-pc-windows-msvc; do
  [ -d "$(rustc --print target-libdir --target "$t")" ] || { echo "vm-check.sh (VM): run in the VM: rustup target add $t" >&2; exit 97; }
done
if [ ! -f build/.key ] || [ "$(cat build/.key)" != "$key" ] || [ ! -f build/ts-src/go.mod ]; then
  echo "=== the VM has no current patched tailscaled: building it"
  rm -rf build/ts-src build/bin build/android build/.key
  scripts/fetch-android.sh
  TAILSOCKS_ANDROID="$PWD/build/android" scripts/build-daemon.sh
  echo "$key" > build/.key
fi
export TAILSOCKS_ANDROID="$PWD/build/android"
exec scripts/"$script" < /dev/null
REMOTE
  local code=$?
  stop_vm
  trap - INT TERM
  case "$code" in
    0) add "linux arm64 (tart VM)" PASSED ;;
    97) add "linux arm64 (tart VM)" "FAILED (the VM is not set up, see above)"; failed=1 ;;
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
if [ "$failed" = 0 ]; then
  echo "Everything that ran passed. The NOT CHECKED systems need the manual steps above."
else
  echo "FAILED: something that ran did not pass."
fi
exit "$failed"
