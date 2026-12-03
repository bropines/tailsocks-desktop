#!/bin/bash
# Check the tag of a release and write its notes:
#
#   scripts/release-notes.sh TAG FILE
#
# It prints kind=release, kind=beta or kind=alpha. As in the Android app, a
# release such as v0.2.0 has its own section in CHANGELOG.md, and a beta such as
# v0.2.0-beta.1 shows [Unreleased]. An alpha such as v0.1.0-alpha.1 has the
# section of its own version, [0.1.0-alpha.1]. The tag is always "v" and the version in Cargo.toml. The
# app offers no other tags, see go/internal/update.
#
# The notes name the Android version of the patches, from patches/core.env. It
# is exactly that version only if the Android checkout has its tag (vX.Y.Z) on
# that commit. Otherwise the notes say that there may be newer changes, and
# this warns. They never name the commit, because it may not be public.
set -euo pipefail
fail() { echo "release-notes.sh: $*" >&2; exit 1; }
[ $# = 2 ] || fail "usage: scripts/release-notes.sh TAG FILE"
tag="$1" file="$2"
repo="$(cd "$(dirname "$0")/.." && pwd)"
. "$repo/patches/core.env"
. "$repo/scripts/core-lib.sh"

number='(0|[1-9][0-9]{0,8})'
if [[ "$tag" =~ ^v$number\.$number\.$number$ ]]; then
  kind=release section="${tag#v}"
elif [[ "$tag" =~ ^v$number\.$number\.$number-beta\.[1-9][0-9]{0,8}$ ]]; then
  kind=beta section=Unreleased
elif [[ "$tag" =~ ^v$number\.$number\.$number-alpha\.[1-9][0-9]{0,8}$ ]]; then
  kind=alpha section="${tag#v}"
else
  fail "the tag must look like v1.2.0, v1.2.0-beta.1 or v1.2.0-alpha.1, not like $tag"
fi
version="$(sed -n 's/^version = "\(.*\)"/\1/p' "$repo/Cargo.toml" | head -n 1)"
[ "$tag" = "v$version" ] || fail "the tag is $tag, but the version in Cargo.toml is $version"

notes="$(awk -v title="## [$section]" '
  /^## / { on = ($0 == title || index($0, title " ") == 1); next }
  on { print }
' "$repo/CHANGELOG.md")"
[[ "$notes" =~ [^[:space:]] ]] || fail "CHANGELOG.md has nothing under [$section]"

# Without the checkout or the tag nothing is proven.
tagged="$(git -C "$android" rev-parse -q --verify "refs/tags/v$ANDROID_VERSION^{commit}" 2> /dev/null || true)"
if [ "$tagged" = "$ANDROID_COMMIT" ]; then
  core="The patches of tailscaled that are shared with Android are those of TailSocks for Android $ANDROID_VERSION."
else
  echo "release-notes.sh: WARNING: nothing proves that the shared patches are exactly those of Android $ANDROID_VERSION, see docs/RELEASE.md" >&2
  core="The patches of tailscaled that are shared with Android are based on TailSocks for Android $ANDROID_VERSION. They may have newer changes that are not in an Android release."
fi
since="What has changed since the last stable release:"
grep -qE '^## \[[0-9]+\.[0-9]+\.[0-9]+\]' "$repo/CHANGELOG.md" || since="There is no stable release yet. This is what TailSocks Desktop has:"
{
  if [ "$kind" = alpha ]; then
    cat <<EOF
**This is an alpha**: an early build, made to be tried and to find what is wrong. Things may not work, break or change, and nothing here is promised to be stable. Until you choose, an alpha also looks for newer alphas and betas, and a stable version does not: Settings, Updates, Betas. To go back, turn the switch off and install the first stable release when it is out.

$since

EOF
  fi
  if [ "$kind" = beta ]; then
    cat <<EOF
**This is a beta**: a build of the next version, made to be tested before it is finished. Something in it may not work. Until you choose, a beta also looks for newer betas, and a stable version does not. To go back, turn off "Beta versions" in the settings and install the next stable release when it is out.

$since

EOF
  fi
  printf '%s\n\n' "$notes"
  cat <<EOF
$core

README.md says how to install, update and remove TailSocks. The packages have no signature of a known developer: macOS blocks a downloaded copy at first, and Windows may warn about it. Compare the checksum of your file with SHA256SUMS. It shows a broken download, but not who made the file.
EOF
} > "$file"
echo "kind=$kind"
