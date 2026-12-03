#!/bin/bash
# Build ByeDPI (ciadpi) into build/bin/GOOS-GOARCH, next to tailscaled, with
# its licence and a record of what it was built from. It downloads nothing and
# needs no git:
#
#   scripts/build-byedpi.sh SOURCE.tar.gz
#   scripts/build-byedpi.sh --check SOURCE.tar.gz   only checks the source
#
# scripts/byedpi-source.sh makes the archive. It must have exactly the files
# of packaging/byedpi/files.sha256 with exactly these contents, and only these
# are compiled. What is needed on each system is in packaging/byedpi/README.md.
# CC is the compiler.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
fail() { echo "build-byedpi.sh: $*" >&2; exit 1; }
sha() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
. "$repo/packaging/byedpi/pin.env"
list="$repo/packaging/byedpi/files.sha256"

only_check=0
if [ "${1:-}" = --check ]; then only_check=1; shift; fi
[ $# = 1 ] && [ -f "$1" ] || fail "give the source archive that scripts/byedpi-source.sh makes"
archive="$1"
names="$(sed 's/^[0-9a-f]*  //' "$list")"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# The names are compared before anything is unpacked, so there is no path, no
# second file of the same name and nothing unexpected. "<" because GNU tar
# takes the colon of a Windows path for a host.
found="$(tar -tzf - < "$archive" | LC_ALL=C sort)" || fail "$archive cannot be read"
[ "$found" = "$names" ] || {
  diff <(echo "$names") <(echo "$found") >&2 || true
  fail "$archive does not have exactly the files of packaging/byedpi/files.sha256 (< is missing, > is unexpected)"
}
unpack() {
  local f
  mkdir "$1"
  tar -xzf - -C "$1" < "$archive"
  for f in $names; do
    [ -f "$1/$f" ] && [ ! -L "$1/$f" ] || fail "$f in $archive is not a plain file"
  done
  # Windows puts "*" before the names.
  # shellcheck disable=SC2086
  (cd "$1" && sha $names | sed 's/ \*/  /') > "$work/found"
  diff "$list" "$work/found" >&2 || fail "the files in $archive are not those of $BYEDPI_COMMIT"
}
unpack "$work/a"
if [ "$only_check" = 1 ]; then
  echo "The archive has exactly the files of ByeDPI $BYEDPI_COMMIT."
  exit 0
fi

goos="${GOOS:-$(go env GOHOSTOS)}" goarch="${GOARCH:-$(go env GOHOSTARCH)}"
# As in its Makefile. The compiler's own protections stay on. Assertions too:
# without them it would go on in a wrong state.
files="packets.c main.c conev.c proxy.c desync.c mpool.c extend.c"
flags="-std=c99 -O2 -D_DEFAULT_SOURCE -I." end="" ext=""
case "$goos-$goarch" in
  darwin-arm64) cc="${CC:-cc}" flags="$flags -arch arm64 -mmacosx-version-min=13.0" ;;
  darwin-amd64) cc="${CC:-cc}" flags="$flags -arch x86_64 -mmacosx-version-min=13.0" ;;
  linux-amd64 | linux-arm64)
    [ "$(go env GOHOSTOS)-$(go env GOHOSTARCH)" = "$goos-$goarch" ] || [ -n "${CC:-}" ] || fail "set CC to a compiler for $goos-$goarch"
    cc="${CC:-cc}" end="-s -Wl,--build-id=none"
    ;;
  windows-amd64)
    # Upstream supports only MinGW, and MSVC does not have getopt.h.
    cc="${CC:-x86_64-w64-mingw32-gcc}" ext=.exe files="$files win_service.c"
    end="-static -s -Wl,--no-insert-timestamp -lws2_32 -lmswsock"
    ;;
  *) fail "there is no build for $goos-$goarch" ;;
esac
command -v "$cc" > /dev/null || fail "there is no compiler $cc"

# Two folders with the same steps must give the same program.
unpack "$work/b-with-a-longer-name"
for copy in a b-with-a-longer-name; do
  # The flags are lists of words.
  # shellcheck disable=SC2086
  (cd "$work/$copy" && SOURCE_DATE_EPOCH=0 LC_ALL=C "$cc" $flags -o "ciadpi$ext" $files $end)
done
cmp "$work/a/ciadpi$ext" "$work/b-with-a-longer-name/ciadpi$ext" || fail "two builds are different"

# package.sh compares the record with the pin and with the program.
out="$repo/build/bin/$goos-$goarch"
mkdir -p "$out"
rm -f "$out/ciadpi$ext" "$out/ciadpi.LICENSE" "$out/ciadpi.build"
install -m 755 "$work/a/ciadpi$ext" "$out/"
install -m 644 "$work/a/LICENSE" "$out/ciadpi.LICENSE"
{
  echo "commit $BYEDPI_COMMIT"
  echo "tree $BYEDPI_TREE"
  echo "files $(sha < "$list" | cut -d' ' -f1)"
  echo "program $(sha < "$out/ciadpi$ext" | cut -d' ' -f1)"
} > "$out/ciadpi.build"
"$cc" --version | head -n 1
cat "$out/ciadpi.build"
