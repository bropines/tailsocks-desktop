#!/bin/bash
# Check everything: formatting, lints for the three systems, and all tests,
# also those with the real tailscaled. It stops at the first error and skips
# nothing. It needs build-daemon.sh once (setup-worktree.sh in a worktree).
#
# The fast gate for every push is scripts/pre-push.sh (a few minutes, tests with
# -short); this one is the full check, and scripts/vm-check.sh runs it on all
# systems that are reachable. It runs on macOS, Linux and Windows (Git Bash).
#
# To use less of the computer: CARGO_BUILD_JOBS=3 GOFLAGS=-p=2 scripts/check.sh
# TEST_PARALLEL is how many parallel tests of a Go package run at once, 6 if it
# is not set. Most of them wait for tailscaled, so a strong computer can take more.
#
# CHECK_SCOPE says how much (the fast and heavy scopes are no longer used by the
# workflows, they stay for splitting the work by hand):
#   all    (default) everything above
#   fast   everything but the Go tests of the slow packages (HEAVY below),
#          which the full run covers
#   heavy  only the Go tests of the packages in CHECK_PKGS (a list of the
#          import paths that follow ./), with the real tailscaled
set -euo pipefail
cd "$(dirname "$0")/.."
scope="${CHECK_SCOPE:-all}"
# The Go packages whose tests take over 20 seconds (measured on a hosted runner
# with -race), most of them with the real tailscaled.
HEAVY="internal/server cmd/tailsocks cmd/tailsocks-cat internal/supervisor internal/admin internal/logfile internal/managed"
case "$scope" in all | fast | heavy) ;; *) echo "CHECK_SCOPE must be all, fast or heavy" >&2; exit 1 ;; esac
what="looking for the tools"
trap 'code=$?; [ $code = 0 ] || echo "check.sh FAILED: $what" >&2' EXIT
step() { what="$1"; echo "== $what"; }
fail() { echo "$*" >&2; exit 1; }

for c in cargo rustc go gofmt; do
  command -v "$c" > /dev/null || fail "$c is missing: install Rust (rustup.rs) and Go (go.dev/dl)"
done
# These change what is built or tested.
unset GOOS GOARCH TAILSOCKS_BIN TAILSOCKS_TAILSCALED TAILSOCKS_CIADPI TAILSOCKS_BUILD
os="$(go env GOHOSTOS)"
bin="build/bin/$os-$(go env GOHOSTARCH)"
ext=""; [ "$os" != windows ] || ext=.exe
for f in build/ts-src/go.mod "$bin/tailscaled$ext"; do
  [ -e "$f" ] || fail "$f is missing. Run scripts/build-daemon.sh, or in a worktree scripts/setup-worktree.sh MAIN_CHECKOUT"
done
# This computer's own system is checked with all targets instead.
others=""
for t in darwin:aarch64-apple-darwin windows:x86_64-pc-windows-msvc linux:x86_64-unknown-linux-gnu; do
  [ "${t%%:*}" != "$os" ] && [ "$scope" != heavy ] || continue
  t="${t#*:}"
  [ -d "$(rustc --print target-libdir --target "$t")" ] || fail "The Rust target $t is missing. Run: rustup target add $t"
  others="$others $t"
done

if [ "$scope" != heavy ]; then
  step "cargo fmt"
  cargo fmt --all --check
  step "clippy for this computer"
  cargo clippy --locked --workspace --all-targets -- -D warnings
  for t in $others; do
    step "clippy for $t"
    cargo clippy --locked --workspace --target "$t" -- -D warnings
  done

  step "gofmt"
  # go/third_party/wf stays as upstream wrote it, apart from its README's list.
  # gofmt prints backslashes on Windows.
  bad="$(gofmt -l go | tr '\\' / | grep -v '^go/third_party/wf/' || true)"
  [ -z "$bad" ] || fail "Run gofmt -w on:
  $bad"
  for t in darwin windows linux; do
    step "go vet for $t"
    # Without cgo, as the packages are built: on a Windows host cgofuse would
    # need the headers of WinFsp.
    (cd go && CGO_ENABLED=0 GOOS=$t go vet ./...)
  done
fi
step "go test"
race="-race"
# On Windows without cgo, as the packages are built (cgofuse would need the
# headers of WinFsp), so without -race there: the race detector needs cgo.
[ "$os" != windows ] || race=""
gotest() { (cd go && env ${cgo:+CGO_ENABLED=0} go test $race -count=1 -timeout 40m -parallel "${TEST_PARALLEL:-6}" "$@"); }
[ "$os" != windows ] || cgo=1
if [ "$scope" = heavy ]; then
  [ -n "${CHECK_PKGS:-}" ] || fail "CHECK_SCOPE=heavy needs CHECK_PKGS"
  pkgs=""; for p in $CHECK_PKGS; do pkgs="$pkgs ./$p"; done
  # shellcheck disable=SC2086
  gotest $pkgs
  echo "check.sh: the packages passed"
  exit 0
elif [ "$scope" = fast ]; then
  # Packages that are not HEAVY, by import path. They run with -short.
  pat="$(for p in $HEAVY; do printf '/go/%s$|' "$p"; done)"
  pkgs="$(cd go && go list ./... | grep -Ev "${pat%|}" | tr '\n' ' ')"
  # shellcheck disable=SC2086
  gotest -short $pkgs
else
  gotest ./...
fi
# Our copy of wf is its own module, outside ./...; its Windows test is in the kit.
(cd go && go test -count=1 github.com/tailscale/wf/internal/arenaalign)

# The Rust tests start tailsocksd, so it must be the current one.
step "building the layer"
scripts/build-layer.sh
step "cargo test"
cargo test --locked --workspace
echo "check.sh: everything passed"
