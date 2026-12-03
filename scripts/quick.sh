#!/bin/bash
# The check for daily work and pushes to core-next: formatting, and the tests
# and lints of what changed since a commit and of what depends on it.
#
#   scripts/quick.sh BASE      for example core-next, or HEAD~2
#
# What is not committed counts too. It is NOT the full check, and says at the
# end what it left out. If scripts/affected.py cannot tell what is affected, it
# tests nothing and fails. Before a merge to main and before a release run
# scripts/check.sh.
#
# To use less of the computer: CARGO_BUILD_JOBS=3 GOFLAGS=-p=2 scripts/quick.sh BASE
# TEST_PARALLEL is the same as in check.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
[ $# = 1 ] || { echo "Usage: scripts/quick.sh BASE" >&2; exit 2; }
what="finding out what is affected"
trap 'code=$?; [ $code = 0 ] || echo "quick.sh FAILED: $what" >&2' EXIT
step() { what="$1"; echo "== $what"; }
fail() { echo "$*" >&2; exit 1; }

# The same as in check.sh: these change what is built or tested.
unset GOOS GOARCH TAILSOCKS_BIN TAILSOCKS_TAILSCALED TAILSOCKS_CIADPI TAILSOCKS_BUILD
os="$(go env GOHOSTOS)"
ext=""; [ "$os" != windows ] || ext=.exe
for f in build/ts-src/go.mod "build/bin/$os-$(go env GOHOSTARCH)/tailscaled$ext"; do
  [ -e "$f" ] || fail "$f is missing. Run scripts/build-daemon.sh, or in a worktree scripts/setup-worktree.sh MAIN_CHECKOUT"
done

step "what changed since $1"
plan="$(python3 scripts/affected.py "$1")"
packages=() crates=() layer=no
while read -r kind value; do
  case "$kind" in
    full) fail "Only the full check is enough: $value. Nothing was tested. Run scripts/check.sh" ;;
    go) packages+=("./$value"); echo "Go: $value" ;;
    crate) crates+=(-p "$value"); echo "Rust: $value" ;;
    layer) layer=yes ;;
    ignored|left|"") ;;
    *) fail "scripts/affected.py printed: $kind $value" ;;
  esac
done <<< "$plan"

step "cargo fmt"
cargo fmt --all --check
step "gofmt"
bad="$(gofmt -l go)"
[ -z "$bad" ] || fail "Run gofmt -w on:
$bad"

if [ ${#crates[@]} != 0 ]; then
  step "clippy for this computer"
  cargo clippy --locked "${crates[@]}" --all-targets -- -D warnings
  for t in darwin:aarch64-apple-darwin windows:x86_64-pc-windows-msvc linux:x86_64-unknown-linux-gnu; do
    [ "${t%%:*}" != "$os" ] || continue
    t="${t#*:}"
    step "clippy for $t"
    [ -d "$(rustc --print target-libdir --target "$t")" ] || fail "The Rust target $t is missing. Run: rustup target add $t"
    cargo clippy --locked "${crates[@]}" --target "$t" -- -D warnings
  done
fi
if [ ${#packages[@]} != 0 ]; then
  for t in darwin windows linux; do
    step "go vet for $t"
    (cd go && GOOS=$t go vet "${packages[@]}")
  done
  step "go test"
  (cd go && go test -race -count=1 -timeout 40m -parallel "${TEST_PARALLEL:-6}" "${packages[@]}")
fi
if [ $layer = yes ]; then
  step "building the layer"
  scripts/build-layer.sh
fi
if [ ${#crates[@]} != 0 ]; then
  step "cargo test"
  cargo test --locked "${crates[@]}"
fi

echo
echo "quick.sh: what it ran has passed. This is NOT the full check."
echo "Left out, with their tests and lints:"
left="$(sed -n 's/^left /  /p' <<< "$plan")"
echo "${left:-  no package or crate}"
ignored="$(sed -n 's/^ignored /  /p' <<< "$plan")"
[ -z "$ignored" ] || echo "Changed files that no test uses:
$ignored"
echo "Also left out: the tests on other systems, the core's own tests and scripts/break-tests.py."
echo "Before a merge to main and before a release, run scripts/check.sh."
