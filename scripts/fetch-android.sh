#!/bin/bash
# For GitHub Actions: make a small clone of the public Android repository in
# build/android that has exactly the commit in patches/core.env. Nothing else
# says which one. prepare-tree.sh reads it through TAILSOCKS_ANDROID and then
# checks the stamp of the patches, which is also only in patches/core.env.
#
# On your own computer use your normal clone of the Android repository instead.
# TAILSOCKS_ANDROID_URL is for tests of this script.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
fail() { echo "fetch-android.sh: $*" >&2; exit 1; }
. "$repo/patches/core.env"
url="${TAILSOCKS_ANDROID_URL:-https://github.com/bropines/tailsocks}"
dir="$repo/build/android"
case "$ANDROID_COMMIT" in
  "" | *[!0-9a-f]*) fail "ANDROID_COMMIT in patches/core.env is not a full commit: ${ANDROID_COMMIT:-empty}" ;;
esac
[ "${#ANDROID_COMMIT}" = 40 ] || fail "ANDROID_COMMIT in patches/core.env is not a full commit: $ANDROID_COMMIT"
[ ! -e "$dir" ] || fail "build/android is already there"

git init -q "$dir"
git -C "$dir" fetch -q --no-tags --depth 1 "$url" "$ANDROID_COMMIT" || {
  rm -rf "$dir"
  fail "the commit $ANDROID_COMMIT (Android $ANDROID_VERSION) could not be fetched from $url. If the error above is not about the network, the commit is not public: publish it, or change all lines in patches/core.env"
}
got="$(git -C "$dir" rev-parse FETCH_HEAD)"
[ "$got" = "$ANDROID_COMMIT" ] || fail "$url sent $got instead of $ANDROID_COMMIT"
git -C "$dir" update-ref refs/heads/pinned "$got"
echo "build/android has Android $ANDROID_VERSION (${got:0:9})"
