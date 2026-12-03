#!/bin/bash
# Make a git worktree able to build and test. Usage, from inside the worktree:
#   scripts/setup-worktree.sh [--own-tree] /path/to/the/main/checkout
# Without --own-tree the patched Tailscale tree is shared and must not change:
# never run build-daemon.sh then. With it, for work on patches/, the worktree
# makes its own tree, and you run build-daemon.sh with TAILSOCKS_ANDROID set as
# this script prints. After a change in go/ run build-layer.sh.
set -euo pipefail
own=0
if [ "${1:-}" = --own-tree ]; then own=1; shift; fi
main="$(cd "$1" && pwd)"
cd "$(dirname "$0")/.."
[ "$main" != "$PWD" ] || { echo "this is the main checkout" >&2; exit 1; }
out="bin/$(go env GOHOSTOS)-$(go env GOHOSTARCH)"
mkdir -p "build/$out"
if [ $own = 1 ]; then
  [ ! -L build/ts-src ] || rm build/ts-src # only the link
  mkdir -p build/downloads
  cp -n "$main"/build/downloads/*.tar.gz build/downloads/ || true
  export TAILSOCKS_ANDROID="${TAILSOCKS_ANDROID:-$(cd "$main/../tailsocks" && pwd)}"
  scripts/build-daemon.sh
  echo "For every build-daemon.sh here: TAILSOCKS_ANDROID=$TAILSOCKS_ANDROID"
else
  [ -L build/ts-src ] || [ ! -e build/ts-src ] || { echo "build/ts-src is this worktree's own tree" >&2; exit 1; }
  ln -sfn "$main/build/ts-src" build/ts-src
  cp "$main/build/$out/tailscale" "$main/build/$out/tailscaled" "build/$out/"
  scripts/build-layer.sh
fi
