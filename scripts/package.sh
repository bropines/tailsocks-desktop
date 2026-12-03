#!/bin/bash
# Make a portable package in build/package: a folder, its archive and the
# archive's checksum. Nothing is signed with a real identity, notarized,
# published or installed. It takes tailscale and tailscaled as build-daemon.sh
# or build-core.sh made them, ciadpi (ByeDPI) as build-byedpi.sh made it, and
# builds the rest. TAILSOCKS_BYEDPI=no makes a package without ByeDPI.
# hev-socks5-tunnel, as build-hev.sh made it, goes into the folder for TUN;
# TAILSOCKS_HEV=no makes a package without it.
#
#   scripts/package.sh [darwin-arm64|darwin-amd64|windows-amd64|linux-amd64|linux-arm64]
#
# The default is this computer. Each package is made on its own system. Only a
# Mac makes both of its packages, the others need their own processor.
#
# The release workflow runs it on all five systems. Only macOS arm64 was run by
# hand here; read for Git Bash and Linux (no BSD-only flags on those paths) but
# NOT TESTED ON WINDOWS AND LINUX. Windows needs Git Bash and the MSVC
# toolchain, and prepare-tree.sh is not tested there either. build/ts-src and
# build/bin/windows-amd64 may also come from another computer.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/build-tags.sh
fail() { echo "package.sh: $*" >&2; exit 1; }
sha() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

hostos="$(go env GOHOSTOS)" host="$(go env GOHOSTOS)-$(go env GOHOSTARCH)"
target="${1:-$host}"
case "$target" in
  darwin-arm64) rust=aarch64-apple-darwin ;;
  darwin-amd64) rust=x86_64-apple-darwin ;;
  windows-amd64) rust=x86_64-pc-windows-msvc ;;
  linux-amd64) rust=x86_64-unknown-linux-gnu ;;
  linux-arm64) rust=aarch64-unknown-linux-gnu ;;
  *) fail "there is no package for $target" ;;
esac
[ "$target" = "$host" ] || [ "${target%-*}-$hostos" = darwin-darwin ] || fail "$target cannot be made on $host"
[ -d "$(rustc --print target-libdir --target "$rust")" ] || fail "The Rust target $rust is missing. Run: rustup target add $rust"

# As in build-core.sh: the licences are those of exactly these builds.
export CGO_ENABLED=0 GOOS="${target%-*}" GOARCH="${target#*-}"
ext=""; [ "$GOOS" != windows ] || ext=.exe
from="build/bin/$GOOS-$GOARCH"
for f in build/ts-src/go.mod "$from/tailscaled$ext" "$from/tailscale$ext"; do
  [ -f "$f" ] || fail "$f is missing. Run scripts/build-daemon.sh, or in a worktree scripts/setup-worktree.sh MAIN_CHECKOUT. With the tree but for another processor: GOOS=$GOOS GOARCH=$GOARCH scripts/build-core.sh"
done
version="$(sed -n 's/^version = "\(.*\)"/\1/p' Cargo.toml | head -n 1)"
[ -n "$version" ] || fail "Cargo.toml has no version"

# ByeDPI must be from the pinned source. The version that it prints is the
# same for other source, so build-byedpi.sh writes down what it used.
byedpi=""
case "${TAILSOCKS_BYEDPI:-yes}" in
  yes)
    byedpi=ciadpi list=packaging/byedpi/files.sha256
    for f in "$from/ciadpi$ext" "$from/ciadpi.LICENSE" "$from/ciadpi.build"; do
      [ -f "$f" ] || fail "$f is missing. Run GOOS=$GOOS GOARCH=$GOARCH scripts/build-byedpi.sh SOURCE.tar.gz, see packaging/byedpi/README.md. TAILSOCKS_BYEDPI=no makes a package without ByeDPI"
    done
    . packaging/byedpi/pin.env
    record="commit $BYEDPI_COMMIT
tree $BYEDPI_TREE
files $(sha < "$list" | cut -d' ' -f1)
program $(sha < "$from/ciadpi$ext" | cut -d' ' -f1)"
    [ "$(cat "$from/ciadpi.build")" = "$record" ] ||
      fail "$from/ciadpi$ext was not built from the source in packaging/byedpi, or was changed. Run scripts/build-byedpi.sh again"
    [ "$(sha < "$from/ciadpi.LICENSE" | cut -d' ' -f1)" = "$(sed -n 's/  LICENSE$//p' "$list")" ] ||
      fail "$from/ciadpi.LICENSE is not the licence of ByeDPI. Run scripts/build-byedpi.sh again"
    ;;
  no) echo "This package has no ByeDPI." ;;
  *) fail "TAILSOCKS_BYEDPI must be yes or no" ;;
esac

# hev-socks5-tunnel for TUN via hev, from the pinned archive, see
# packaging/hev/README.md. The service runs it as root.
hev=""
case "${TAILSOCKS_HEV:-yes}" in
  yes)
    hev=hev-socks5-tunnel
    for f in "$from/$hev$ext" "$from/$hev.LICENSE" "$from/$hev.build"; do
      [ -f "$f" ] || fail "$f is missing. Run GOOS=$GOOS GOARCH=$GOARCH scripts/build-hev.sh ARCHIVE, see packaging/hev/README.md. TAILSOCKS_HEV=no makes a package without it"
    done
    . packaging/hev/pin.env
    record="version $HEV_VERSION
archive $HEV_SHA256
program $(sha < "$from/$hev$ext" | cut -d' ' -f1)"
    if [ "$GOOS" = windows ]; then
      for f in "$from/wintun.dll" "$from/wintun.LICENSE"; do
        [ -f "$f" ] || fail "$f is missing. Run scripts/build-hev.sh again, see packaging/hev/README.md"
      done
      record="$record
wintun $WINTUN_SHA256"
      [ "$(sha < "$from/wintun.dll" | cut -d' ' -f1)" = "$WINTUN_SHA256" ] || fail "$from/wintun.dll is not the pinned one"
      grep -q 'Prebuilt Binaries License' "$from/wintun.LICENSE" || fail "$from/wintun.LICENSE is not the licence of wintun.dll"
    fi
    [ "$(cat "$from/$hev.build")" = "$record" ] ||
      fail "$from/$hev$ext was not built from the archive in packaging/hev/pin.env, or was changed. Run scripts/build-hev.sh again"
    grep -q 'Permission is hereby granted, free of charge' "$from/$hev.LICENSE" || fail "$from/$hev.LICENSE is not hev's MIT licence"
    ;;
  no) echo "This package has no hev-socks5-tunnel: TUN via hev will say that it is missing." ;;
  *) fail "TAILSOCKS_HEV must be yes or no" ;;
esac

programs="tailsocksd tailscaled tailscale tailsocks-cat"
[ ! -d go/cmd/tailsocks ] || programs="$programs tailsocks"
# The app and the layer get the same one, so the app can tell that a layer is
# from an older package of the same version. Never take one from outside.
TAILSOCKS_BUILD="$(date -u +%Y%m%d%H%M%S)"
export TAILSOCKS_BUILD
rm -f "$from/tailsocksd$ext" "$from/tailsocks$ext" "$from/tailsocks-cat$ext" # never pack old ones
scripts/build-layer.sh
for p in $programs; do
  [ -f "$from/$p$ext" ] || fail "scripts/build-layer.sh did not make $from/$p$ext"
done
programs="$programs $byedpi" # it is copied, signed and searched like the others

# No program may hold the paths of the builder's folders, see check_paths. The
# last one that fits is used, and the others may be anywhere.
native() { if [ "$GOOS" = windows ]; then cygpath -w "$1"; else echo "$1"; fi; }
home="$(native "$HOME")" cargo_home="$(native "${CARGO_HOME:-$HOME/.cargo}")" here="$(native "$PWD")"
flags="--remap-path-prefix=$home=~"$'\x1f'"--remap-path-prefix=$cargo_home=cargo"
flags="$flags"$'\x1f'"--remap-path-prefix=$here=tailsocks"
# So that Windows needs no separate Visual C++ runtime.
[ "$GOOS" != windows ] || flags="$flags"$'\x1f'"-Ctarget-feature=+crt-static"
CARGO_ENCODED_RUSTFLAGS="$flags" cargo build --release --locked -p tailsocks-app --target "$rust" --target-dir target

out=build/package
name="TailSocks-$version-$GOOS-$GOARCH"
dir="$out/$name"
rm -rf "$dir" "$dir.zip" "$dir.tar.gz" "$dir".*.sha256
bin="$dir" licenses="$dir/licenses"
if [ "$GOOS" = darwin ]; then
  contents="$dir/TailSocks.app/Contents"
  bin="$contents/MacOS" licenses="$contents/Resources/licenses"
fi
mkdir -p "$bin" "$licenses"
cp "target/$rust/release/tailsocks-desktop$ext" "$bin/"
for p in $programs; do cp "$from/$p$ext" "$bin/"; done
# "Connect as disk" on Windows, see go/cmd/tailsocks-mount. It loads WinFsp,
# which is not in the package; the app links to its page. Without cgo, and
# without a console window. NOT CHECKED: no package with it was made yet.
if [ "$GOOS" = windows ]; then
  (cd go && go build -trimpath -buildvcs=false -ldflags "-s -w -H=windowsgui" -o "../$bin/tailsocks-mount.exe" ./cmd/tailsocks-mount)
fi
if [ "$GOOS" = linux ]; then
  cp packaging/icon/fox_sock.png "$dir/icon.png"
  install -m 755 packaging/linux/menu.sh "$dir/"
fi

# TUN, an experimental feature: what its service needs, for the commands that
# the app shows (tunCommands in go/internal/server/tun.go). They are run in this
# folder, by an administrator, once. The service gets its own tailscaled.
# On Windows wintun.dll sits beside them: the one in the hev archive, unchanged.
# NOT CHECKED: no package with these files has been made yet.
tun="$dir/tun" tunbin="$dir/tun"
[ "$GOOS" != windows ] || tunbin="$tun/bin"
mkdir -p "$tunbin"
tunprograms="tailsocks-service"
[ "$GOOS" = darwin ] || tunprograms="$tunprograms tailsocks-lookup"
for p in $tunprograms; do
  (cd go && go build -trimpath -buildvcs=false -ldflags "-s -w" -o "../$tunbin/$p$ext" "./cmd/$p")
done
cp "$from/tailscaled$ext" "$tunbin/"
[ -z "$hev" ] || cp "$from/$hev$ext" "$tunbin/"
[ -z "$hev" ] || [ "$GOOS" != windows ] || cp "$from/wintun.dll" "$tunbin/"
case "$GOOS" in
  linux) install -m 644 packaging/linux/tailsocks-tun.service packaging/linux/tailsocks-block.service "$tun/" ;;
  darwin) install -m 644 packaging/macos/io.github.bropines.tailsocks-desktop.tun.plist "$tun/" ;;
esac

# Our own licence is where people see it, and with the others. On macOS people
# keep only the app, whose page of licences shows it too.
cp LICENSE "$dir/LICENSE.txt"
mkdir "$licenses/tailsocks"
cp LICENSE "$licenses/tailsocks/"
cp crates/tailsocks-app/src/screens/world_map/NATURAL-EARTH.txt "$licenses/tailsocks/" # the coast of the map
cp crates/tailsocks-app/src/design/os_icons/SIMPLE-ICONS.txt "$licenses/tailsocks/" # the marks of the systems
if [ -n "$hev" ]; then
  mkdir "$licenses/hev-socks5-tunnel"
  install -m 644 "$from/$hev.LICENSE" "$licenses/hev-socks5-tunnel/LICENSE"
  if [ "$GOOS" = windows ]; then
    mkdir "$licenses/wintun"
    install -m 644 "$from/wintun.LICENSE" "$licenses/wintun/LICENSE.txt"
  fi
fi
if [ -n "$byedpi" ]; then
  mkdir "$licenses/byedpi"
  install -m 644 "$from/ciadpi.LICENSE" "$licenses/byedpi/LICENSE"
fi

# The licences of Rust, of every crate in the app, and of the fonts.
cargo run --release --locked -q -p tailsocks-licenses --target-dir target -- "$rust" "$licenses/rust"

# The licences of Tailscale, of Go and of every module in the Go programs.
goroot="$(go env GOROOT)"
golicense="$goroot/LICENSE"
[ -f "$golicense" ] || golicense="$goroot/../LICENSE" # Homebrew
mkdir "$licenses/go"
cp "$golicense" "$licenses/go/"
modules() { go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' "$@"; }
mods="$(cd build/ts-src && modules -tags "$TS_TAGS" ./cmd/tailscaled ./cmd/tailscale)"
mods="$mods
$(cd go && modules ./cmd/...)"
mkdir "$licenses/tailscale.com"
cp build/ts-src/LICENSE build/ts-src/PATENTS "$licenses/tailscale.com/"
echo "$mods" | tr '\\' / | LC_ALL=C sort -u | while read -r path folder; do
  [ "$path" != tailscale.com ] || continue
  to="$licenses/$path"
  mkdir -p "$to"
  for f in "$folder"/LICENSE* "$folder"/COPYING* "$folder"/NOTICE* "$folder"/PATENTS*; do
    [ ! -f "$f" ] || install -m 644 "$f" "$to/"
  done
  compgen -G "$to/LICENSE*" > /dev/null || compgen -G "$to/COPYING*" > /dev/null || fail "no licence file in $folder"
done

if [ "$GOOS" = darwin ]; then
  # macOS allows only numbers here. The app itself shows the beta.
  sed "s/@VERSION@/${version%%-*}/g" packaging/macos/Info.plist > "$contents/Info.plist"
  mkdir -p "$contents/Resources/ru.lproj"
  cp packaging/macos/ru.lproj/ServicesMenu.strings "$contents/Resources/ru.lproj/"
  plutil -lint -s "$contents/Info.plist" "$contents/Resources/ru.lproj/ServicesMenu.strings"
  set="$out/TailSocks.iconset" # iconutil wants this ending
  rm -rf "$set"
  mkdir "$set"
  for size in 16 32 128 256 512; do
    sips -z "$size" "$size" packaging/icon/1024.png --out "$set/icon_${size}x$size.png" > /dev/null
    sips -z "$((size * 2))" "$((size * 2))" packaging/icon/1024.png --out "$set/icon_${size}x$size@2x.png" > /dev/null
  done
  iconutil -c icns -o "$contents/Resources/TailSocks.icns" "$set"
  # The widgets and the actions for Shortcuts, see packaging/macos/widgets.
  # They need macOS 14, the rest of the app runs on 13 without them.
  # TAILSOCKS_WIDGETS=no makes a package without them, and without Xcode.
  widgets=""
  case "${TAILSOCKS_WIDGETS:-yes}" in
    yes)
      widgets="$out/widgets-$GOARCH"
      arch="$GOARCH"; [ "$arch" != amd64 ] || arch=x86_64
      TAILSOCKS_VERSION="${version%%-*}" scripts/build-widgets.sh "$arch" "$widgets"
      mkdir -p "$contents/PlugIns" "$contents/Extensions"
      ditto "$widgets/TailSocksWidgets.appex" "$contents/PlugIns/TailSocksWidgets.appex"
      ditto "$widgets/TailSocksIntents.appex" "$contents/Extensions/TailSocksIntents.appex"
      cp "$widgets/tailsocks-widgets" "$bin/"
      ;;
    no) echo "This package has no widgets." ;;
    *) fail "TAILSOCKS_WIDGETS must be yes or no" ;;
  esac
  # "-" is ad hoc: no identity and no keychain. Without a seal over the whole
  # bundle macOS calls a downloaded copy damaged. With an ad hoc signature each
  # build is another program to macOS, which asks for its permissions again.
  # TAILSOCKS_SIGN names a certificate in the keychain. It is only for local
  # builds: a certificate of one's own means nothing on another Mac.
  sign="${TAILSOCKS_SIGN:--}"
  for p in $programs; do codesign -f --timestamp=none -s "$sign" "$bin/$p"; done
  for p in $tunprograms tailscaled $hev; do codesign -f --timestamp=none -s "$sign" "$tunbin/$p"; done
  if [ -n "$widgets" ]; then
    # Inside out: the extensions keep their sandbox, without which macOS
    # loads none of them.
    codesign -f --timestamp=none -s "$sign" "$bin/tailsocks-widgets"
    for e in PlugIns/TailSocksWidgets.appex Extensions/TailSocksIntents.appex; do
      codesign -f --timestamp=none -o runtime -s "$sign" \
        --entitlements packaging/macos/widgets/Shared/Sandbox.entitlements "$contents/$e"
    done
  fi
  codesign -f --timestamp=none -s "$sign" "$dir/TailSocks.app"
  codesign --verify --deep --strict "$dir/TailSocks.app"
fi

# Also with the other kind of slashes. grep fails with 2 if it cannot read.
check_paths() {
  local path code
  for path in "$here" "$cargo_home" "$(native "$(go env GOMODCACHE)")"; do
    for path in "$path" "${path//\\//}"; do
      code=0
      LC_ALL=C grep -aqF -- "$path" "$1" || code=$?
      [ "$code" != 0 ] || fail "${1##*/} holds the builder's path $path"
      [ "$code" = 1 ] || fail "${1##*/} could not be searched"
    done
  done
}
for p in tailsocks-desktop $programs; do check_paths "$bin/$p$ext"; done
if [ "$GOOS" = darwin ] && [ -n "${widgets:-}" ]; then
  check_paths "$bin/tailsocks-widgets"
  check_paths "$contents/PlugIns/TailSocksWidgets.appex/Contents/MacOS/TailSocksWidgets"
  check_paths "$contents/Extensions/TailSocksIntents.appex/Contents/MacOS/TailSocksIntents"
fi
[ "$GOOS" != windows ] || check_paths "$bin/tailsocks-mount.exe"
for p in $tunprograms; do check_paths "$tunbin/$p$ext"; done

# The app and ByeDPI need a glibc as new as the newest function that they use,
# so a package from a new system does not start on older ones. The default is
# that of Ubuntu 22.04. The Go programs are static.
if [ "$GOOS" = linux ]; then
  most="${TAILSOCKS_GLIBC:-2.35}"
  for p in tailsocks-desktop $byedpi; do
    symbols="$(objdump -T "$bin/$p")" || fail "objdump is needed to find out which glibc $p needs"
    needs="$(grep -o 'GLIBC_[0-9][0-9.]*' <<< "$symbols" | sed 's/GLIBC_//' | sort -Vu | tail -n 1)"
    [ -n "$needs" ] || fail "objdump does not say which glibc $p needs"
    echo "$p needs glibc $needs."
    [ "$(printf '%s\n' "$needs" "$most" | sort -V | tail -n 1)" = "$most" ] ||
      fail "that is newer than $most. Build it on an older system, such as Ubuntu 22.04. TAILSOCKS_GLIBC=$needs is only for packages that nobody else gets"
  done
fi

(
  cd "$dir"
  find . -type f ! -name SHA256SUMS | LC_ALL=C sort | while IFS= read -r f; do sha "$f"; done > ../SHA256SUMS.new
  mv ../SHA256SUMS.new SHA256SUMS
)
cd "$out"
case "$GOOS" in
  darwin) archive="$name.zip"; ditto -c -k --norsrc --noextattr --noacl --keepParent "$name" "$archive" ;;
  windows) archive="$name.zip"; "$(cygpath "$SYSTEMROOT")/System32/tar.exe" -a -cf "$archive" "$name" ;;
  *) archive="$name.tar.gz"; tar --owner=0 --group=0 -czf "$archive" "$name" ;;
esac
sha "$archive" > "$archive.sha256"
echo "Sizes in bytes:"
for f in "${bin#"$out/"}"/*"$ext" "$archive"; do
  [ ! -f "$f" ] || printf '%12s  %s\n' "$(wc -c < "$f" | tr -d ' ')" "${f##*/}"
done
echo "$PWD/$archive"
