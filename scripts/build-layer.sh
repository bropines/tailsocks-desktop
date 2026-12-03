#!/bin/bash
# Build tailsocksd, the command line program tailsocks, and tailsocks-cat for
# TailCat into build/bin/GOOS-GOARCH. They need build/ts-src, see build-daemon.sh.
set -euo pipefail
cd "$(dirname "$0")/../go"
. ../scripts/build-tags.sh
export CGO_ENABLED=0 GOOS="${GOOS:-$(go env GOHOSTOS)}" GOARCH="${GOARCH:-$(go env GOHOSTARCH)}"
version="$(sed -n 's/^version = "\(.*\)"/\1/p' ../Cargo.toml | head -n 1)"
ext=""; [ "$GOOS" != windows ] || ext=.exe
for name in tailsocksd tailsocks tailsocks-cat; do
  # tailcat can also serve SSH and files. These tags leave that out.
  tags=""; [ "$name" != tailsocks-cat ] || tags="$TS_TAGS,ts_omit_ssh"
  # Only package.sh sets TAILSOCKS_BUILD.
  go build -trimpath -buildvcs=false -tags "$tags" \
    -ldflags "-s -w -X main.version=$version -X main.build=${TAILSOCKS_BUILD:-}" \
    -o "../build/bin/$GOOS-$GOARCH/$name$ext" "./cmd/$name"
done
