#!/bin/bash
# Make the source archive for scripts/build-byedpi.sh from a local clone of
# ByeDPI. The clone is only read, and nothing is downloaded:
#
#   scripts/byedpi-source.sh CLONE OUT.tar.gz
#
# It has exactly the files of packaging/byedpi/files.sha256 from the pinned
# commit. Other computers need only this archive, not the clone.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
fail() { echo "byedpi-source.sh: $*" >&2; exit 1; }
sha() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
. "$repo/packaging/byedpi/pin.env"
[ $# = 2 ] || fail "give the clone of $BYEDPI_REPO and the archive to write"
[ ! -e "$2" ] || fail "$2 already exists"

tree="$(git -C "$1" rev-parse --verify "$BYEDPI_COMMIT^{tree}")" || fail "$1 does not have $BYEDPI_COMMIT"
[ "$tree" = "$BYEDPI_TREE" ] || fail "the tree of $BYEDPI_COMMIT is $tree, not $BYEDPI_TREE"
new="$(mktemp)"
trap 'rm -f "$new"' EXIT
# Without the line endings of this computer. The commit's time is in the
# archive, and the current time is not.
# shellcheck disable=SC2046
git -C "$1" -c core.autocrlf=false -c core.eol=lf -c tar.umask=0022 archive --format=tar "$BYEDPI_COMMIT" \
  -- $(sed 's/^[0-9a-f]*  //' "$repo/packaging/byedpi/files.sha256") | gzip -9n > "$new"
"$repo/scripts/build-byedpi.sh" --check "$new"
cp "$new" "$2"
chmod 644 "$2"
wc -c < "$2"
sha "$2"
