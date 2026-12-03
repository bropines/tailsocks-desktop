#!/bin/bash
# Build hev-socks5-tunnel for TUN via hev into build/bin/GOOS-GOARCH, next to
# tailscaled, with its licence and a record of what it was built from:
#
#   scripts/build-hev.sh --fetch DIR        download the pinned archive into DIR
#   scripts/build-hev.sh ARCHIVE.tar.xz     check and build
#   scripts/build-hev.sh --check ARCHIVE    only check
#
# The archive must have the SHA-256 of packaging/hev/pin.env. GOOS and GOARCH
# choose the target, CC the compiler. packaging/hev/README.md says what each
# system needs. Built on macOS for darwin-arm64 (2026-12-02); the others are
# NOT CHECKED. For windows-amd64 it also installs wintun.dll and its licence.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
fail() { echo "build-hev.sh: $*" >&2; exit 1; }
sha() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
. "$repo/packaging/hev/pin.env"
name="hev-socks5-tunnel-$HEV_VERSION"

if [ "${1:-}" = --fetch ]; then
  [ $# = 2 ] && [ -d "$2" ] || fail "give an existing folder to download into"
  out="$2/$name.tar.xz"
  [ ! -e "$out" ] || fail "$out already exists"
  # The proxy of the environment is used as it is.
  curl -fL --proto '=https' -o "$out.part" "$HEV_URL"
  [ "$(sha < "$out.part" | cut -d' ' -f1)" = "$HEV_SHA256" ] || { rm -f "$out.part"; fail "the download does not have the pinned SHA-256"; }
  mv "$out.part" "$out"
  echo "$out"
  exit 0
fi

only_check=0
if [ "${1:-}" = --check ]; then only_check=1; shift; fi
[ $# = 1 ] && [ -f "$1" ] || fail "give the archive from scripts/build-hev.sh --fetch"
archive="$1"
[ "$(sha < "$archive" | cut -d' ' -f1)" = "$HEV_SHA256" ] || fail "$archive is not the pinned archive of $name"
# Every name must be inside the one folder, without "..", before anything
# is unpacked.
tar -tJf - < "$archive" | while IFS= read -r f; do
  case "$f" in
    "$name"/* | "$name") ;;
    *) fail "$archive has $f outside $name/" ;;
  esac
  case "/$f/" in */../*) fail "$archive has $f" ;; esac
done
if [ "$only_check" = 1 ]; then
  echo "The archive is $name with the pinned SHA-256."
  exit 0
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
tar -xJf - -C "$work" < "$archive"
src="$work/$name"
[ -f "$src/LICENSE" ] && [ -f "$src/third-part/lwip/src/core/tcp.c" ] || fail "$archive lacks the licence or its submodules"

goos="${GOOS:-$(go env GOHOSTOS)}" goarch="${GOARCH:-$(go env GOHOSTARCH)}"
ext=""
args=()
case "$goos-$goarch" in
  darwin-arm64) args=(CC="${CC:-cc} -arch arm64 -mmacosx-version-min=13.0" STRIP=strip) ;;
  darwin-amd64) args=(CC="${CC:-cc} -arch x86_64 -mmacosx-version-min=13.0" STRIP=strip) ;;
  linux-amd64 | linux-arm64)
    [ "$(go env GOHOSTOS)-$(go env GOHOSTARCH)" = "$goos-$goarch" ] || [ -n "${CC:-}" ] || fail "set CC to a compiler for $goos-$goarch"
    args=(CC="${CC:-cc}")
    ;;
  windows-amd64)
    # Upstream builds Windows only with clang for MSVC, from its own Makefile
    # (OS=Windows_NT), as its CI does: run this in Git Bash from an x64 Visual
    # Studio developer prompt, with GNU make and clang on PATH. MinGW does not
    # build 2.20 (mode_t, MSG_TRUNC, usleep, _setjmp, #pragma warning) and its
    # coroutine switch would be untested, so it is not used, and the archive is
    # never patched. packaging/hev/README.md has the steps.
    [ "${OS:-}" = Windows_NT ] || fail "Windows hev is built on Windows, in Git Bash from an x64 Visual Studio developer prompt (packaging/hev/README.md)"
    for t in make clang llvm-ar; do command -v "$t" > /dev/null || fail "$t is not on PATH (packaging/hev/README.md)"; done
    [ "${VSCMD_ARG_TGT_ARCH:-}" = x64 ] && [ -n "${INCLUDE:-}" ] || fail "start Git Bash from the x64 Native Tools prompt of Visual Studio, so that INCLUDE and LIB are set"
    ext=.exe
    args=(ARCH=x64)
    ;;
  *) fail "there is no build for $goos-$goarch" ;;
esac
make -C "$src" -j"$(getconf _NPROCESSORS_ONLN 2> /dev/null || echo 2)" "${args[@]}" > "$work/make.log" 2>&1 || {
  tail -n 40 "$work/make.log" >&2
  fail "make failed"
}
built="$src/bin/hev-socks5-tunnel$ext"
[ -f "$built" ] || fail "make did not make bin/hev-socks5-tunnel$ext"

out="$repo/build/bin/$goos-$goarch"
mkdir -p "$out"
rm -f "$out/hev-socks5-tunnel$ext" "$out/hev-socks5-tunnel.LICENSE" "$out/hev-socks5-tunnel.build"
install -m 755 "$built" "$out/"
install -m 644 "$src/LICENSE" "$out/hev-socks5-tunnel.LICENSE"
if [ "$goos" = windows ]; then
  # hev loads wintun.dll from its own folder (LoadLibraryExW with
  # LOAD_LIBRARY_SEARCH_APPLICATION_DIR), so it ships next to it, unchanged:
  # the licence forbids changing it. It comes from the pinned archive and has
  # its own pinned SHA-256.
  w="$src/third-part/wintun"
  [ "$(sha < "$w/bin/amd64/wintun.dll" | cut -d' ' -f1)" = "$WINTUN_SHA256" ] || fail "wintun.dll of the archive is not the pinned one"
  rm -f "$out/wintun.dll" "$out/wintun.LICENSE"
  install -m 755 "$w/bin/amd64/wintun.dll" "$out/wintun.dll"
  install -m 644 "$w/LICENSE.txt" "$out/wintun.LICENSE"
fi
{
  echo "version $HEV_VERSION"
  echo "archive $HEV_SHA256"
  echo "program $(sha < "$out/hev-socks5-tunnel$ext" | cut -d' ' -f1)"
  [ "$goos" != windows ] || echo "wintun $WINTUN_SHA256"
} > "$out/hev-socks5-tunnel.build"
cat "$out/hev-socks5-tunnel.build"
