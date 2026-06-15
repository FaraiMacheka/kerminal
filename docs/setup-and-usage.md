# Setup and Usage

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

## Tests

```powershell
.\scripts\test.ps1
```

This script builds the Rust DLL before `go test`, adds the Rust output directory to `PATH`, and uses workspace-local Go cache directories so test execution is repeatable on a clean machine.

## Config

The app creates `build\debug\config.json` on first run.

Supported keys:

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

The default path persists startup state, ensures the session store exists, writes `build\debug\last-frame.ansi`, and writes `build\debug\runtime-check.json` with structured startup verification details.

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

`--import-putty` imports PuTTY sessions from `HKCU\Software\SimonTatham\PuTTY\Sessions` into `build\debug\sessions.json` before the launcher opens.

## Packaging

```powershell
.\scripts\package.ps1
```

This produces `build\package\kerminal-windows-amd64.zip`.

## CI

GitHub Actions workflows are provided in `.github\workflows\ci.yml` and `.github\workflows\release.yml`.
