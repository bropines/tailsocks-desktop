#!/bin/bash
# Show what the Android repository has changed in the shared core since the
# commit that this repository uses (patches/core.env). It only reports: it
# changes nothing, and it only reads committed files.
#
#   scripts/android-diff.sh [REF]          compare with REF (default: HEAD of the
#                                          Android checkout). Exit code 1 if the
#                                          patches or the Tailscale version differ.
#   scripts/android-diff.sh --pin [REF]    print the lines for patches/core.env
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
. "$repo/scripts/core-lib.sh"
. "$repo/patches/core.env"
pin=0
if [ "${1:-}" = --pin ]; then pin=1; shift; fi
ref="${1:-HEAD}"
need_android "$ref"
to="$(git -C "$android" rev-parse "$ref^{commit}")"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/to"
export_core "$to" "$tmp/to"
version="$(git -C "$android" show "$to:version.properties" | sed -n 's/^[A-Za-z_]*[Vv][Ee][Rr][Ss][Ii][Oo][Nn]_*[Nn][Aa][Mm][Ee] *= *//p' | head -n 1)"

if [ $pin = 1 ]; then
  echo "ANDROID_VERSION=${version:-unknown}"
  echo "ANDROID_COMMIT=$to"
  echo "PATCH_STAMP=$(core_stamp "$tmp/to")"
  exit 0
fi

need_android "$ANDROID_COMMIT"
g() { git -C "$android" "$@"; }
echo "Here:    Android $ANDROID_VERSION, ${ANDROID_COMMIT:0:9}"
echo "Android: ${version:-unknown}, ${to:0:9}"
g merge-base --is-ancestor "$ANDROID_COMMIT" "$to" || echo "WARNING: the pinned commit is not in the history of $ref"
[ -z "$(g branch -r --contains "$to" 2> /dev/null)" ] && echo "note: that commit is on no remote branch that this checkout knows"

core="appctr/patches/*.patch appctr/TAILSCALE_VERSION"
echo
echo "Patches and the Tailscale version (shared core):"
changed="$(g diff --name-status "$ANDROID_COMMIT" "$to" -- $core)"
echo "${changed:-  no changes}" | sed 's/^/  /'
echo
echo "Go code of the Android bridge (appctr). Decide for each whether the desktop needs it:"
bridge="$(g diff --name-status "$ANDROID_COMMIT" "$to" -- appctr ':!appctr/patches' ':!appctr/TAILSCALE_*')"
echo "${bridge:-no changes}" | sed 's/^/  /'
echo
echo "Commits (look for new features and fixes, see docs/PARITY.md):"
commits="$(g log --format='%h %s' "$ANDROID_COMMIT..$to")"
echo "${commits:-none}" | sed 's/^/  /'
[ -z "$changed" ]
