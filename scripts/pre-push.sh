#!/bin/bash
# The fast local gate before a push, a few minutes: formatting, lints for the
# three systems, go vet for the three systems, the Rust unit tests and the Go
# tests with -short. Tests that need a real tailscaled, the network or long
# timing call integ.Need(t) and are skipped here: scripts/check.sh runs them.
# GitHub only builds and runs no tests, so this is what keeps a pull request green.
#
#   scripts/pre-push.sh              run the gate
#   scripts/pre-push.sh --no-cross   do not lint the other systems (listed as NOT CHECKED)
#   scripts/pre-push.sh --install    make it the git pre-push hook of this clone
#   scripts/pre-push.sh --uninstall  remove that hook (only ours)
#
# It needs build-daemon.sh once, like check.sh. After it: integration tests are
# scripts/check.sh, all systems are scripts/vm-check.sh (before a tag).
# To use less of the computer: CARGO_BUILD_JOBS=3 GOFLAGS=-p=2 scripts/pre-push.sh
set -euo pipefail
cd "$(dirname "$0")/.."
marker="# tailsocks-desktop pre-push hook (scripts/pre-push.sh --install)"
fail() { echo "pre-push.sh: $*" >&2; exit 1; }

cross=1
mode=run
for a in "$@"; do
  case "$a" in
    --no-cross) cross=0 ;;
    --install) mode=install ;;
    --uninstall) mode=uninstall ;;
    -h | --help) awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; exit 0 ;;
    *) fail "unknown option $a (see --help)" ;;
  esac
done

if [ "$mode" != run ]; then
  hooks="$(git rev-parse --git-path hooks)"
  hook="$hooks/pre-push"
  if [ "$mode" = install ]; then
    if [ -e "$hook" ] && ! grep -qF "$marker" "$hook"; then
      fail "$hook already exists and is not ours. Add the line  scripts/pre-push.sh  to it yourself, or move it away"
    fi
    mkdir -p "$hooks"
    cat > "$hook" <<HOOK
#!/bin/sh
$marker
# Skip once with: git push --no-verify
root="\$(git rev-parse --show-toplevel)" || exit 1
[ -x "\$root/scripts/pre-push.sh" ] || exit 0
exec "\$root/scripts/pre-push.sh"
HOOK
    chmod +x "$hook"
    echo "Installed $hook"
  else
    if [ ! -e "$hook" ]; then echo "No pre-push hook in $hooks"; exit 0; fi
    grep -qF "$marker" "$hook" || fail "$hook is not ours, left as it is"
    rm -f "$hook"
    echo "Removed $hook"
  fi
  exit 0
fi

what="looking for the tools"
total_start="$(date +%s)"
ran=""
trap 'code=$?; [ $code = 0 ] || echo "pre-push.sh FAILED at: $what" >&2' EXIT
# step NAME COMMAND...: announce, time, run; a failure stops everything.
step() {
  what="$1"; shift
  echo ""
  echo "=== $what"
  local t0
  t0="$(date +%s)"
  "$@"
  local secs=$(($(date +%s) - t0))
  echo "--- $what: ${secs}s"
  ran="$ran
  ${secs}s  $what"
}

for c in cargo rustc go gofmt git; do
  command -v "$c" > /dev/null || fail "$c is missing: install Rust (rustup.rs) and Go (go.dev/dl)"
done
# These change what is built or tested.
unset GOOS GOARCH TAILSOCKS_BIN TAILSOCKS_TAILSCALED TAILSOCKS_CIADPI TAILSOCKS_BUILD
os="$(go env GOHOSTOS)"
bin="build/bin/$os-$(go env GOHOSTARCH)"
ext=""; [ "$os" != windows ] || ext=.exe
for f in build/ts-src/go.mod "$bin/tailscaled$ext"; do
  [ -e "$f" ] || fail "$f is missing. Run scripts/fetch-android.sh (if build/android is not there) and scripts/build-daemon.sh, or in a worktree scripts/setup-worktree.sh MAIN_CHECKOUT"
done

# This computer's own system is linted with all targets instead.
others="" skipped=""
for t in darwin:aarch64-apple-darwin windows:x86_64-pc-windows-msvc linux:x86_64-unknown-linux-gnu; do
  [ "${t%%:*}" != "$os" ] || continue
  t="${t#*:}"
  if [ "$cross" = 0 ]; then
    skipped="$skipped $t"
    continue
  fi
  [ -d "$(rustc --print target-libdir --target "$t")" ] || fail "The Rust target $t is missing. Run: rustup target add $t   (or use --no-cross)"
  others="$others $t"
done

check_gofmt() {
  # go/third_party/wf stays as upstream wrote it. gofmt prints backslashes on Windows.
  local bad
  bad="$(gofmt -l go | tr '\\' / | grep -v '^go/third_party/wf/' || true)"
  [ -z "$bad" ] || fail "Run gofmt -w on:
  $bad"
}
vet() { (cd go && CGO_ENABLED=0 GOOS="$1" go vet ./...); }
# Without cgo on Windows, as the packages are built (cgofuse would need the headers of WinFsp).
gotest() { (cd go && if [ "$os" = windows ]; then export CGO_ENABLED=0; fi; go test -short -count=1 "$@"); }

step "cargo fmt" cargo fmt --all --check
step "gofmt" check_gofmt
step "clippy for this computer" cargo clippy --locked --workspace --all-targets -- -D warnings
for t in $others; do
  step "clippy for $t" cargo clippy --locked --workspace --target "$t" -- -D warnings
done
for t in darwin linux windows; do
  step "go vet for $t" vet "$t"
done
# The Rust tests start tailsocksd, so it must be the current one (as in check.sh).
step "building the layer" scripts/build-layer.sh
step "cargo test" cargo test --locked --workspace
step "go test -short" gotest ./...
# Our copy of wf is its own module, outside ./...
step "go test wf arenaalign" gotest github.com/tailscale/wf/internal/arenaalign

echo ""
echo "pre-push.sh: PASSED in $(($(date +%s) - total_start))s. Ran:$ran"
echo "NOT CHECKED: integration tests (real tailscaled, leaks, TUN), they skip under -short"
for t in $skipped; do echo "NOT CHECKED: clippy $t (--no-cross)"; done
echo "Integration tests: scripts/check.sh; all systems: scripts/vm-check.sh (before a tag)"
