#!/bin/bash
# Build the macOS widgets, the actions for Shortcuts and their helper, see
# packaging/macos/widgets, into OUT:
#
#   scripts/build-widgets.sh arm64|x86_64 OUT
#
# OUT gets TailSocksWidgets.appex (for Contents/PlugIns), TailSocksIntents.appex
# (for Contents/Extensions) and tailsocks-widgets (for Contents/MacOS).
# package.sh calls it. It needs Xcode, not only its command line tools. The
# extensions are signed ad hoc with their entitlements, the helper is not
# signed: package.sh signs everything again. TAILSOCKS_VERSION is the version
# of their Info.plist, which must be that of the app.
set -euo pipefail
cd "$(dirname "$0")/.."
fail() { echo "build-widgets.sh: $*" >&2; exit 1; }
[ $# = 2 ] || fail "usage: scripts/build-widgets.sh arm64|x86_64 OUT"
arch="$1" out="$2"
case "$arch" in arm64|x86_64) ;; *) fail "no such processor: $arch" ;; esac
xcodebuild -version > /dev/null 2>&1 || fail "xcodebuild does not work: Xcode is needed (xcode-select -s /Applications/Xcode.app)"
python3 scripts/widget-strings.py --check

here="$PWD" work="$PWD/build/widgets/$arch"
mkdir -p "$out"
rm -rf "$work" "$out/TailSocksWidgets.appex" "$out/TailSocksIntents.appex" "$out/tailsocks-widgets"
# No program may hold the paths of the builder's folders, see package.sh. The
# list of objects for the debugger has them too, so the symbols are stripped.
map="-file-prefix-map $here=tailsocks -file-prefix-map $HOME=~"
for target in TailSocksWidgets TailSocksIntents; do
  xcodebuild -quiet -project packaging/macos/widgets/TailSocksWidgets.xcodeproj -target "$target" \
    -configuration Release ARCHS="$arch" ONLY_ACTIVE_ARCH=NO \
    MARKETING_VERSION="${TAILSOCKS_VERSION:-0.1}" OTHER_SWIFT_FLAGS="$map" \
    DEPLOYMENT_POSTPROCESSING=YES STRIP_INSTALLED_PRODUCT=YES STRIP_STYLE=non-global \
    SYMROOT="$work" OBJROOT="$work/obj" build
  ditto "$work/Release/$target.appex" "$out/$target.appex"
done
# shellcheck disable=SC2086 # $map is several arguments
xcrun swiftc -O $map -target "$arch-apple-macos13.0" \
  packaging/macos/widgets/Helper/main.swift -o "$out/tailsocks-widgets"
