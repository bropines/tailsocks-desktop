## What and why

<!-- What does this change, and why? Link the issue if there is one. -->

## Checks

- [ ] `scripts/check.sh` passes (or say what did not run: "NOT CHECKED")
- [ ] New or changed texts exist in all six languages (`i18n/`: en, ru, ja, ko, zh-CN, zh-TW)
- [ ] If behaviour changes, the row in `docs/PARITY.md` is updated, with the reason for any difference from Android
- [ ] A core change (patches to `tailscaled`) was made in the Android repository first; `patches/desktop/` holds only desktop-only changes
- [ ] No auth keys, tokens or personal data in code, tests, logs or screenshots

## Systems tested

<!-- macOS / Windows / Linux, proxy / TUN. "Proxy on macOS only" is fine; silently untested is not. -->
