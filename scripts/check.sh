#!/bin/bash
# Check everything: formatting, lints for the three systems, and all tests,
# also those with the real tailscaled. It stops at the first error and skips
# nothing. It needs build-daemon.sh once (setup-worktree.sh in a worktree).
#
# To use less of the computer: CARGO_BUILD_JOBS=3 GOFLAGS=-p=2 scripts/check.sh
# TEST_PARALLEL is how many parallel tests of a Go package run at once, 6 if it
# is not set. Most of them wait for tailscaled, so a strong computer can take more.
set -euo pipefail
cd "$(dirname "$0")/.."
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
  [ "${t%%:*}" != "$os" ] || continue
  t="${t#*:}"
  [ -d "$(rustc --print target-libdir --target "$t")" ] || fail "The Rust target $t is missing. Run: rustup target add $t"
  others="$others $t"
done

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
step "go test"
# Go's test cache does not see changes outside go/: of tailscaled and schema/.
# With -race those with the real tailscaled take longer than Go's 10 minutes.
# On Windows without cgo, as the packages are built (cgofuse would need the
# headers of WinFsp), so without -race there: the race detector needs cgo.
if [ "$os" = windows ]; then
  (cd go && CGO_ENABLED=0 go test -count=1 -timeout 40m -parallel "${TEST_PARALLEL:-6}" ./...)
else
  (cd go && go test -race -count=1 -timeout 40m -parallel "${TEST_PARALLEL:-6}" ./...)
fi
# Our copy of wf is its own module, outside ./...; its Windows test is in the kit.
(cd go && go test -count=1 github.com/tailscale/wf/internal/arenaalign)

# The Rust tests start tailsocksd, so it must be the current one.
step "building the layer"
scripts/build-layer.sh
step "cargo test"
cargo test --locked --workspace
echo "check.sh: everything passed"
