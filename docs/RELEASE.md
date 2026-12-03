# Release procedure

GitHub only builds. `.github/workflows/build.yml` runs for `v*` tags, for pull requests (also from forks) and by hand, without secrets. It builds the five packages, each on its own system, and checks that every program in them starts (`scripts/smoke.sh`: versions and help, no network or account). On a `v*` tag it also creates a **draft** pre-release. macOS is ad hoc signed; other packages are unsigned. The workflow header lists disabled features: ByeDPI only on macOS, hev TUN absent on Windows, widgets only on macOS. All testing happens on the maintainers' own computers; the optional `deep.yml` (full suites on hosted systems) runs only by hand or on a `deep-*` tag and may be flaky there. This procedure also supports manual builds.

Only the author decides when to publish and publishes the release. Agents must not create the public repository, tag or GitHub release without explicit author consent. Mark every unfinished check **NOT CHECKED**; it is not a pass. A draft is not publication.

## 1. Core

1. `patches/core.env` must pin a **published** Android release: public tag `v$ANDROID_VERSION` must point exactly to `ANDROID_COMMIT`. The current pin contains changes newer than 6.6.4 and does not meet this requirement. The public tag must exist independently of the local clone.
2. Run `scripts/android-diff.sh` to inspect changes; `scripts/android-diff.sh --pin vX.Y.Z` prints replacement `core.env` lines. An empty diff does not prove publication.
3. After changing the core, run `scripts/build-daemon.sh`, `scripts/check.sh` and the [TEST-PHASE.md](TEST-PHASE.md) leak tests on that core: `keep-on`, `switch-on`, `allow-on`, `guard`, and unprotected `keep-off` and `switch-off` controls. Each control must show the leak. Results from another core do not apply.
4. Update the core version in both changelogs and remove claims about newer changes. The app test checks the version, not that wording.

## 2. Public repository review

The public repository starts with **one new commit**, made in a separate directory from the finished commit's files, without old branches, tags or Git notes. Verify `git log --all` shows one commit. Before publication, a person must review all included source, patches, tests, documentation and images for:

- Unfixed or unreleased core vulnerabilities, including disclosures in patches and reports. Do not publish files marked “do not publish” without the author's decision. Prefer releasing with or after Android.
- Private paths, computer and device names, addresses, email and keys.
- `CLAUDE.md`, internal plans, reports and agent notes: the author decides what to disclose.

OS icons from Simple Icons (CC0, `design/os_icons/paths.rs`) represent Apple, Windows, Linux (Tux), Android, FreeBSD and OpenBSD devices. The marks remain their owners' trademarks. Use them monochrome and unmodified as OS indicators, without implying affiliation or endorsement; exclude them from the app icon, cover screenshots and names. The author decides whether to retain them; `OsIcon::Generic` in `os_icons::of` is a simple replacement. Individual owners' trademark rules are **NOT CHECKED**.

Windows packages include `tailsocks-mount.exe`, but never WinFsp or its installer. Users install WinFsp from <https://winfsp.dev>; the app links there and both README files mention the requirement. cgofuse dynamically loads its DLL; cgofuse's MIT license is included in `licenses/`. WinFsp's [GPLv3 with FLOSS exception](https://github.com/winfsp/winfsp/blob/master/License.txt) does not apply to the package on the stated basis that WinFsp itself is not distributed.

The author still decides the public commit name and email. A signed-out person must check the repository page and README links.

## 3. Version and notes

- Set the version in `Cargo.toml` and update `Cargo.lock` for `--locked`. The tag is `v` followed by exactly that version. Alpha and beta builds search for prereleases automatically; stable builds do so only when “Betas” is enabled. The app offers only matching tags.
- Alpha displays its version section, e.g. `## [0.1.0-alpha.1] - DATE`; beta displays `[Unreleased]`. For stable releases add `## [0.1.0] - DATE` to both changelogs. Include only features present and checked in this release, consistently in both languages and in `README.md` and `README_RU.md`.
- Generate and read the complete release notes:

  ```bash
  scripts/release-notes.sh v0.1.0-alpha.1 /path/to/notes.md
  ```

  The script checks the tag and warns if the Android release pin is unproven; publication requires no warning. It checks a local Android tag, not whether that tag is public on GitHub.

## 4. Checks and packages

1. Run `scripts/check.sh` and `scripts/vm-check.sh` successfully on the release commit and verify `git status --short` is empty. The tag builds the five packages, smoke-checks them and drafts the pre-release with **no test gate**, so this local full check is the gate. Release flow: full check on the three systems, tag, GitHub builds the packages and drafts the pre-release, check the assets, publish. `vm-check.sh` runs what it can reach (here and the Linux VM) and prints the steps for the Windows PC and its Ubuntu VM; run those too. Anything left out is **NOT CHECKED**.
2. Build all five packages with `scripts/package.sh` on their respective systems, from the **same commit**, including any transferred tree or core:

   | Platform | Package |
   |---|---|
   | macOS Apple silicon | `TailSocks-VERSION-darwin-arm64.zip` |
   | macOS Intel | `TailSocks-VERSION-darwin-amd64.zip` |
   | Windows x64 | `TailSocks-VERSION-windows-amd64.zip` |
   | Linux x64 | `TailSocks-VERSION-linux-amd64.tar.gz` |
   | Linux arm64 | `TailSocks-VERSION-linux-arm64.tar.gz` |

   Leave `TAILSOCKS_SIGN` unset; a private signature is not meaningful on other computers.
3. Check every package for `LICENSE.txt`, and `licenses/tailsocks/LICENSE`, `licenses/rust` and `licenses/go` (inside `TailSocks.app` on macOS). Linux also needs `licenses/rust/sctk-adwaita-*/Cantarell-OFL.txt`; all need `NotoEmoji-OFL.txt`, `licenses/tailsocks/SIMPLE-ICONS.txt` and `NATURAL-EARTH.txt`. Verify its internal `SHA256SUMS`. Search binaries for the builder's home directory name. `tailscaled` and `tailscale` must either exclude the Tailscale web client or include licenses for all its contents; otherwise do not release without the author's decision.
4. Linux glibc requirements depend on the build host. Put the newest version from the following output in the README and test the package on a system with that version:

   ```bash
   objdump -T tailsocks-desktop | grep -o 'GLIBC_[0-9.]*' | sort -Vu
   ```
5. The author accepted Microsoft's Build Tools and C runtime terms on 02.12.2026: Visual Studio Community terms for one person and an open-source project, with the C runtime embedded as redistributable code. Recheck if an organization builds it.
6. On each system, download and unpack the finished archive, then test launch, login, proxy, exit node, files, logout, restart, stop and removal as described in the README. Check Gatekeeper and SmartScreen on macOS and Windows. Record anything untested in the README, notes and changelogs.

## 5. Checksums

Place the five archives and their `.sha256` files in an empty directory:

```bash
version=0.1.0-alpha.1
for p in darwin-arm64.zip darwin-amd64.zip windows-amd64.zip linux-amd64.tar.gz linux-arm64.tar.gz; do
  f="TailSocks-$version-$p"
  sum="$(cut -d' ' -f1 "$f.sha256")" && echo "$sum  $f" | shasum -a 256 -c - && echo "$sum  $f" >> SHA256SUMS || { echo "ERROR: $f"; break; }
done
```

On Linux use `sha256sum --check --strict -` instead of `shasum -a 256 -c -`. `SHA256SUMS` must contain exactly five lines.

## 6. Draft and publication

1. Obtain the author's permission to create a GitHub draft. Stop if that tag already has a release or draft; do not replace it.
2. Point the draft tag at the new public-repository commit. Attach notes, five archives, their `.sha256` files and `SHA256SUMS`. Mark alpha and beta **pre-release**, so GitHub does not report them as the latest stable version; the stable app queries that version. Example title: `TailSocks v0.1.0-alpha.1 (alpha)`.
3. Download the draft assets and verify them against `SHA256SUMS` again. The author reviews the draft and NOT CHECKED list and publishes it personally.
4. Signed out of GitHub, verify the published page and assets open, the beta channel finds the release, and an earlier beta offers it if one exists.

Never change a published tag or assets. For a defect, release a new version and note the problem in the old release description.

**Windows builds:** clone both the Android repository for `TAILSOCKS_ANDROID` and TailSocks Desktop with `git -c core.autocrlf=false clone …`. CRLF changes patch fingerprints checked by `prepare-tree.sh` against `patches/core.env`, and makes `tailsocks-licenses` reject license texts such as `texts/NotoEmoji-OFL.txt`.
