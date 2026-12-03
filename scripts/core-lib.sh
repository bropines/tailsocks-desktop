# Sourced by prepare-tree.sh and android-diff.sh. It only reads the Android
# repository, and only committed files.
android="${TAILSOCKS_ANDROID:-$repo/../tailsocks}"
die() { echo "$(basename "$0"): $*" >&2; exit 1; }
sha() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

need_android() {
  git -C "$android" cat-file -e "$1^{commit}" 2> /dev/null ||
    die "commit $1 is not in $android. Set TAILSOCKS_ANDROID to a checkout of the Android repository that has it"
}

# export_core COMMIT DIR: writes the commit's appctr/patches and version files.
export_core() {
  # Exact bytes: core.autocrlf=true (Git for Windows default) would add CR and change the stamp.
  git -C "$android" -c core.autocrlf=false -c core.eol=lf archive "$1" appctr/patches appctr/TAILSCALE_VERSION appctr/TAILSCALE_SHA256 appctr/go.mod |
    tar -x -C "$2"
}

# The same checksum as PATCH_STAMP in the Android build.sh.
core_stamp() { cat "$1"/appctr/patches/*.patch "$1"/appctr/TAILSCALE_VERSION | sha | cut -d' ' -f1; }
