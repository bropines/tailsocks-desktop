#!/bin/bash
# Prepare build/ts-src (see prepare-tree.sh), then build tailscale, tailscaled
# and our Go programs into build/bin/GOOS-GOARCH. The Go module in go/ uses the
# same tree, so the LocalAPI types always match the daemon.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
"$repo/scripts/prepare-tree.sh"
export GOOS="${GOOS:-$(go env GOHOSTOS)}" GOARCH="${GOARCH:-$(go env GOHOSTARCH)}"
"$repo/scripts/build-core.sh"
"$repo/scripts/build-layer.sh"
ls -lh "$repo/build/bin/$GOOS-$GOARCH"
