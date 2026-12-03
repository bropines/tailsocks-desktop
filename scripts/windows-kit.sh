#!/bin/bash
# Build build/windows-kit: the layer's Go tests for Windows amd64 and what they
# need. It is only for the disposable test VM; run.cmd refuses to run
# elsewhere. The script sends it nowhere and only reads build/ts-src.
set -euo pipefail
cd "$(dirname "$0")/.."
repo="$PWD"
. scripts/build-tags.sh
fail() { echo "windows-kit.sh: $*" >&2; exit 1; }
[ -f build/ts-src/go.mod ] || fail "build/ts-src is missing. Run scripts/build-daemon.sh, or in a worktree scripts/setup-worktree.sh MAIN_CHECKOUT"
ver="$(tr -d 'v \r\n' < build/ts-src/.build_version)"
[ -n "$ver" ] || fail "build/ts-src names no version; run scripts/build-daemon.sh"

kit="$repo/build/windows-kit"
rm -rf "$kit" # never leave older files in a kit
mkdir -p "$kit/bin" "$kit/schema"
export CGO_ENABLED=0 GOOS=windows GOARCH=amd64
# The flags of build-daemon.sh and build-layer.sh.
(cd build/ts-src && go build -mod=readonly -trimpath -buildvcs=false -tags "$TS_TAGS" \
  -ldflags "-s -w -X tailscale.com/version.shortStamp=$ver -X tailscale.com/version.longStamp=$ver-tailsocks" \
  -o "$kit/bin/tailscaled.exe" ./cmd/tailscaled)
(cd go && go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$kit/bin/tailsocksd.exe" ./cmd/tailsocksd)
(cd go && go build -trimpath -buildvcs=false -tags "$TS_TAGS,ts_omit_ssh" -ldflags "-s -w" \
  -o "$kit/bin/tailsocks-cat.exe" ./cmd/tailsocks-cat) # the VM has no Go for TestTailcat
# Each test is as deep as in the repository: protocol.test.exe reads
# ../../../schema/v1.json.
for p in protocol account proc logfile redact doctor update taildrop sharedfs supervisor server; do
  mkdir -p "$kit/go/internal/$p"
  (cd go && go test -c -trimpath -o "$kit/go/internal/$p/$p.test.exe" "./internal/$p")
done
# The core's own tests of our patches, on the real system. run.cmd picks them,
# and fails if one of those that it names has not passed.
for p in envknob net/tsdial net/exitallow net/dns net/dns/resolver net/socks5 proxymap wgengine/netstack cmd/tailscaled \
  drive/driveimpl feature/taildrop ipn/ipnlocal ipn/ipnserver logpolicy net/dnscache control/controlhttp control/ts2021 \
  client/local; do
  mkdir -p "$kit/core/$p"
  (cd build/ts-src && go test -c -trimpath -tags "$TS_TAGS" -o "$kit/core/$p/${p##*/}.test.exe" "./$p")
done
# Our copy of wf with the aligned arena (patch 99k), in go/ and in the core.
mkdir -p "$kit/go/third_party/wf" "$kit/core/third_party/wf"
(cd go && go test -c -trimpath -o "$kit/go/third_party/wf/wf.test.exe" github.com/tailscale/wf)
(cd build/ts-src && go test -c -trimpath -tags "$TS_TAGS" -o "$kit/core/third_party/wf/wf.test.exe" github.com/tailscale/wf)
cp schema/v1.json "$kit/schema/"
for l in en ru; do mkdir -p "$kit/i18n/$l" && cp "i18n/$l/diagnostics.ftl" "$kit/i18n/$l/"; done
# Other files that tests compare with, at the places where they look.
for f in packaging/linux/tailsocks-tun.service build/ts-src/ipn/ipnlocal/{peerapi,local}.go; do
  mkdir -p "$kit/${f%/*}" && cp "$f" "$kit/$f"
done
programs="$(grep -c '^call :test ' packaging/windows-kit/run.cmd)"
built="$(find "$kit" -name '*.test.exe' | wc -l | tr -d ' ')"
[ "$programs" = "$built" ] || fail "run.cmd starts $programs programs, but $built were built"
grep -q '@PROGRAMS@' packaging/windows-kit/README.txt || fail "README.txt does not say how many programs there are"
sed "s/@PROGRAMS@/$programs/" packaging/windows-kit/README.txt > "$kit/README.txt"
if LC_ALL=C grep -q '[^ -~[:space:]]' packaging/windows-kit/run.cmd; then fail "run.cmd is not ASCII"; fi
sed 's/$/\r/' packaging/windows-kit/run.cmd > "$kit/run.cmd" # cmd.exe mishandles bare LF

cd "$kit"
find . -type f | LC_ALL=C sort | while IFS= read -r f; do shasum -a 256 "${f#./}"; done > ../windows-kit.sums
mv ../windows-kit.sums SHA256SUMS
cat SHA256SUMS
du -sh "$kit"
