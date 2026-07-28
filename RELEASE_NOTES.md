# kerminal 0.2.0-alpha.1

## Release Type

Unsigned Windows alpha ZIP.

## Supported Platform

- Windows amd64

## Highlights

- Console-hosted local shell and OpenSSH-backed SSH sessions.
- Saved sessions with list, save/edit, delete, validate, import, and export commands.
- User data under `%APPDATA%\Kerminal`.
- Runtime verification report under `build\debug\runtime-check.json`.
- ConPTY-first terminal runtime with pipe fallback when child startup immediately fails.
- User manual at `docs/user-manual.md`.
- Static website at `website/index.html`.

## Known Issues

- No GUI terminal window yet.
- No signed installer yet.
- Pipe fallback is less capable than ConPTY for full-screen terminal applications.
- Cross-platform releases are not part of this alpha.

## Verification

Release packages are created by `scripts\package.ps1`, which verifies the staged
binary before creating the ZIP and emits a package manifest plus SHA256 checksum.
