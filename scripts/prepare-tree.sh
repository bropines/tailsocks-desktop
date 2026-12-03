#!/bin/bash
# Make build/ts-src: Tailscale's official source archive, checked against the
# checksum in the Android repository, with the Android patches of the commit in
# patches/core.env, then patches/desktop and the D0 stubs. Nothing is fuzzy: a
# patch that does not fit exactly stops the script, and the old tree stays.
#
# It does nothing if the tree is already right. The archive is kept in
# build/downloads. TAILSOCKS_ANDROID is the Android checkout (default: next to
# this one); only its committed files are read.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
. "$repo/scripts/core-lib.sh"
. "$repo/patches/core.env"
tree="$repo/build/ts-src"
[ ! -L "$tree" ] || die "build/ts-src belongs to another checkout; run build-layer.sh"

# Everything that decides what the tree holds.
want="$({ echo "$ANDROID_COMMIT $PATCH_STAMP"; go version; cat "$repo"/scripts/{prepare-tree.sh,core-lib.sh,exact.py}
  for f in "$repo"/patches/desktop/*.patch "$repo"/patches/d0_*.go.txt; do
    if [ -f "$f" ]; then echo "${f##*/}"; cat "$f"; fi
  done; } | sha | cut -d' ' -f1)"
if [ "$(cat "$tree/.desktop_stamp" 2> /dev/null)" = "$want" ]; then
  echo "build/ts-src is up to date (Android $ANDROID_VERSION, ${ANDROID_COMMIT:0:9})"
  exit 0
fi

need_android "$ANDROID_COMMIT"
mkdir -p "$repo/build/downloads"
tmp="$(mktemp -d "$repo/build/prepare.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
export_core "$ANDROID_COMMIT" "$tmp"
core="$tmp/appctr"
got="$(core_stamp "$tmp")"
[ "$got" = "$PATCH_STAMP" ] || die "the patches of $ANDROID_COMMIT have the stamp $got, patches/core.env says ${PATCH_STAMP:-nothing}"

tag="$(tr -d ' \r\n' < "$core/TAILSCALE_VERSION")"
sum="$(awk -v v="$tag" '!/^#/ && $2 == v { print $1 }' "$core/TAILSCALE_SHA256")"
[ -n "$sum" ] || die "the Android commit has no checksum for Tailscale $tag"
archive="$repo/build/downloads/tailscale-$tag.tar.gz"
if [ ! -f "$archive" ]; then
  echo "Downloading Tailscale $tag from github.com"
  curl -fsSL -o "$tmp/archive" "https://github.com/tailscale/tailscale/archive/refs/tags/$tag.tar.gz"
  got="$(sha "$tmp/archive" | cut -d' ' -f1)"
  [ "$got" = "$sum" ] || die "the archive of Tailscale $tag has the SHA-256 $got, expected $sum"
  mv "$tmp/archive" "$archive"
fi
got="$(sha "$archive" | cut -d' ' -f1)"
[ "$got" = "$sum" ] || die "$archive has the SHA-256 $got, expected $sum; delete it and try again"
tar -xzf "$archive" -C "$tmp"
src="$tmp/tailscale-${tag#v}"
[ -f "$src/go.mod" ] || die "the archive does not hold tailscale-${tag#v}"

apply() {
  [ -s "$1" ] || die "the patch $1 is empty: a fix was lost"
  # -F0 allows no other context, but Apple's patch still puts a hunk at another
  # line without a word. So each must first be exactly where it says.
  python3 "$repo/scripts/exact.py" "$1" "$src" > "$tmp/exact.log" 2>&1 ||
    die "the patch ${1##*/} does not fit exactly (this check needs python3):
$(cat "$tmp/exact.log")"
  # -E also deletes the files that a patch empties, which Apple's patch does
  # not do by itself.
  patch -p1 -E --batch --forward -F0 -s -d "$src" < "$1" > "$tmp/patch.log" 2>&1 ||
    die "the patch ${1##*/} does not fit:
$(cat "$tmp/patch.log")"
}
n=0
for p in "$core"/patches/*.patch; do apply "$p"; n=$((n + 1)); done
echo "Applied $n patches of Android $ANDROID_VERSION (${ANDROID_COMMIT:0:9}) to Tailscale $tag"
for p in "$repo"/patches/desktop/*.patch; do
  if [ -f "$p" ]; then
    apply "$p"
    echo "Applied desktop/${p##*/}"
  fi
done
left="$(find "$src" -name '*.rej' -o -name '*.orig')"
[ -z "$left" ] || die "a patch left these files: $left"
for f in "$repo"/patches/d0_*.go.txt; do cp "$f" "$src/cmd/tailscaled/$(basename "$f" .txt)"; done

# The patches import a module that upstream does not need. Android pins it.
anet="$(awk '$1 == "github.com/wlynxg/anet" { print $2 }' "$core/go.mod")"
[ -n "$anet" ] || die "the Android go.mod names no version of anet"
(cd "$src" && go get "github.com/wlynxg/anet@$anet" && go mod tidy) > "$tmp/mod.log" 2>&1 ||
  die "the module graph:
$(cat "$tmp/mod.log")"
cp "$core/TAILSCALE_VERSION" "$src/.build_version"
echo "$want" > "$src/.desktop_stamp"

# Only now the old tree goes.
if [ -d "$tree" ]; then mv "$tree" "$tmp/old"; fi
mv "$src" "$tree"
echo "build/ts-src is ready"
