#!/bin/bash
# Build tailscale and tailscaled into build/bin/GOOS-GOARCH from build/ts-src,
# which it only reads. build-daemon.sh runs it after prepare-tree.sh. By itself
# it is for another system than this one, also with a shared tree:
#   GOOS=darwin GOARCH=amd64 scripts/build-core.sh
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
. "$repo/scripts/build-tags.sh"
tree="$repo/build/ts-src"
[ -f "$tree/.build_version" ] || { echo "build-core.sh: build/ts-src is missing. Run scripts/build-daemon.sh" >&2; exit 1; }
ver="$(tr -d 'v \r\n' < "$tree/.build_version")"
export CGO_ENABLED=0 GOOS="${GOOS:-$(go env GOHOSTOS)}" GOARCH="${GOARCH:-$(go env GOHOSTARCH)}"
out="$repo/build/bin/$GOOS-$GOARCH"
ext=""; [ "$GOOS" != windows ] || ext=.exe
mkdir -p "$out"
cd "$tree"
for c in tailscale tailscaled; do
  go build -mod=readonly -trimpath -buildvcs=false -tags "$TS_TAGS" \
    -ldflags "-s -w -X tailscale.com/version.shortStamp=$ver -X tailscale.com/version.longStamp=$ver-tailsocks" \
    -o "$out/$c$ext" "./cmd/$c"
done
