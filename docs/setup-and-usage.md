# Setup and Usage

For a user-first guide, see `docs/user-manual.md`. This file keeps the
developer/build details and command reference together.

## Requirements

- Windows
- Go
- Rust with `cargo`
- PowerShell
- the workspace-local toolchain in `tools\llvm-mingw\bin`
- system `ssh` on `PATH` for SSH sessions

## Build

```powershell
.\scripts\build.ps1
```

Build output is written to `build\debug\`.

## Smoke Test

```powershell
.\scripts\smoke-test.ps1
```

The smoke path verifies the app wiring, session persistence, frame output, and scaffold startup output. It also validates `build\debug\runtime-check.json`, which records whether the Rust runtime could create a startup verification session.

The Rust runtime prefers Windows ConPTY. If ConPTY starts a child process that
immediately exits without output, the runtime falls back to a pipe-backed session
so command and local-shell flows still work. The pipe fallback is less capable
for full-screen terminal applications than ConPTY.

## Tests

```powershell
.\scripts\test.ps1
```

This script builds the Rust DLL before `go test`, adds the Rust output directory to `PATH`, and uses workspace-local Go cache directories so test execution is repeatable on a clean machine.

## Config

The app creates user state in `%APPDATA%\Kerminal` on first run. For test and
CI runs, set `KERMINAL_USER_DATA_DIR` to force a workspace-local user data
directory.

Default user-state files:

- `%APPDATA%\Kerminal\config.json`
- `%APPDATA%\Kerminal\sessions.json`
- `%APPDATA%\Kerminal\app-state.json`
- `%APPDATA%\Kerminal\reports\*.log`

The config file includes a `version` field for future migrations.

Supported keys:

- `version`
- `theme`: `ocean`, `amber`, or `forest`
- `scrollback`: scrollback capacity in lines
- `font.face`: preferred console font face
- `font.width`: optional console font cell width
- `font.height`: console font height
- `font.weight`: console font weight
- `mouse.right_click_paste`: enable right-click paste
- `mouse.shift_select`: enable Shift+drag selection
- `ssh.default_port`: default SSH port

## Default Run

```powershell
.\build\debug\gorustterm.exe
```

The default path persists startup state, ensures the session store exists, and writes `build\debug\runtime-check.json` with structured startup verification details.

For privacy, successful startup does not write `build\debug\last-frame.ansi` by
default because the frame can contain terminal output. To opt into local frame
capture for debugging, set:

```powershell
$env:KERMINAL_WRITE_DIAGNOSTIC_FRAMES = "1"
```

## Runtime Report

`build\debug\runtime-check.json` captures:

- app version and Rust core version
- whether the runtime was available for startup verification
- whether a command-session probe was used
- the verification note recorded by startup
- selected theme and font face
- session count and rendered snapshot dimensions

This file is the current Milestone 5 observability artifact and is useful when the startup path degrades to diagnostics instead of creating a live session.

When `runtime_available` is `false` or the `verification` note reports a bootstrap
failure such as `CreateProcessW failed (os error 87)`, see
[`docs/troubleshooting.md`](troubleshooting.md) for what each stage and error code
means and how to recover.

## Live Mode

```powershell
.\build\debug\gorustterm.exe --live
```

Direct launch examples:

```powershell
.\build\debug\gorustterm.exe --live --local
.\build\debug\gorustterm.exe --live --ssh example.com --user alice --save
.\build\debug\gorustterm.exe --live --connect "Prod SSH"
.\build\debug\gorustterm.exe --live --import-putty
```

## Live Shortcuts

- `Ctrl+T`: open a new tab using the active session definition
- `Ctrl+W`: close the active tab
- `Ctrl+Tab`: switch to the next tab
- `Ctrl+Shift+Tab`: switch to the previous tab
- `Ctrl+F`: open scrollback search
- `F3`: jump to the next search match
- `Shift+F3`: jump to the previous search match
- `Shift+PgUp` / `Shift+PgDn`: move through scrollback by a page
- `Shift+Drag`: select text and copy it to the clipboard
- right click: paste clipboard contents into the active session
- `Ctrl+C`: exit live mode
- when an SSH tab disconnects: `R` reconnects and `Q` closes that tab

## PuTTY Import

`--import-putty` imports PuTTY sessions from `HKCU\Software\SimonTatham\PuTTY\Sessions` into the user session store before the launcher opens.

## Session Import and Export

```powershell
.\build\debug\gorustterm.exe --export-sessions --path .\sessions-export.json
.\build\debug\gorustterm.exe --import-sessions --path .\sessions-export.json
```

The import/export format is the same JSON session array used by the app's
session store.

## Session Management

```powershell
.\build\debug\gorustterm.exe --list-sessions
.\build\debug\gorustterm.exe --save-session --name "Prod SSH" --host example.com --user alice --port 22 --identity C:\keys\id_ed25519
.\build\debug\gorustterm.exe --save-session --name "Prod SSH" --host example.org --user bob --extra-args "-o StrictHostKeyChecking=no"
.\build\debug\gorustterm.exe --delete-session --name "Prod SSH"
.\build\debug\gorustterm.exe --validate-sessions
```

`--save-session` creates a session when the name is new and edits the existing
session when the name already exists. Session matching is case-insensitive.
`Local Shell` is required by the launcher and cannot be deleted.

## Privacy and Bug Reports

Crash reports are written under `%APPDATA%\Kerminal\reports`. They redact SSH
targets, usernames, email addresses, key paths, import/export paths, and extra
SSH arguments where possible.

Create a privacy-safe bug-report bundle with:

```powershell
.\build\debug\gorustterm.exe --bug-report-bundle --path .\kerminal-bug-report.zip
```

The bundle includes a manifest, `runtime-check.json` when present, and redacted
crash/error reports. It excludes `last-frame.ansi`, `config.json`,
`sessions.json`, terminal output, clipboard contents, and private keys.

Clipboard behavior is local-only: Shift-drag selection copies selected terminal
text to the Windows clipboard, and right-click paste sends the current clipboard
text into the active session. Clipboard contents are not written to diagnostic
reports or bug-report bundles.

## Packaging

```powershell
.\scripts\package.ps1
```

This produces:

- `build\package\kerminal-windows-amd64.zip`
- `build\package\kerminal-windows-amd64.zip.sha256`

The ZIP is the initial alpha distribution format. It is unsigned. The package
includes `package-manifest.json`, `VERSION`, `RELEASE_NOTES.md`, and
`signing-plan.md`.

To remove the ZIP distribution, delete the extracted app folder. To remove user
state too, delete `%APPDATA%\Kerminal`.

## CI

GitHub Actions workflows are provided in `.github\workflows\ci.yml` and `.github\workflows\release.yml`.
CI uploads the ZIP and SHA256 checksum as artifacts. Tagged releases attach both
files and use `RELEASE_NOTES.md` as the release body.
