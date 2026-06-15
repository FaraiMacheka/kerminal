# kerminal

`kerminal` is a Windows-first Go + Rust terminal prototype. Go owns startup flow, config, session definitions, the console launcher, and persisted state. Rust owns the terminal runtime exposed through a small C ABI and consumed from Go through cgo.

The repository still targets a console application rather than a GUI terminal window, but it now includes tabbed live sessions, config-driven chrome theming and console font preferences, scrollback search, clipboard-aware selection, PuTTY import, packaging, CI scaffolding, and structured startup verification reporting.

## Current Capabilities

Implemented today:

- Go entrypoint and application wiring in `cmd/gorustterm/` and `internal/app/`
- Rust `cdylib` backend in `rust-core/`
- Windows cgo bridge in `internal/termcore/`
- live console mode with local-shell, quick-connect SSH, saved-session launch, and reconnect handling
- tabbed live sessions with `Ctrl+T`, `Ctrl+W`, and tab switching shortcuts
- searchable scrollback with keyboard navigation
- persisted session storage in `build\debug\sessions.json`
- config-driven theme and console font settings in `build\debug\config.json`
- Shift+drag copy and right-click paste in live mode
- PuTTY session import from the Windows registry
- startup banner state, crash reports, rendered frame output, and `runtime-check.json` under `build\debug\`
- Windows packaging and GitHub Actions workflows

Planned beyond the current scope:

- split panes
- richer terminal-aware mouse forwarding
- deeper clipboard and selection polish
- stronger Rust startup reliability in non-interactive verification paths

## Platform Support

The active runtime path is `windows && cgo`.

- On Windows with cgo enabled, the Go binary links against the Rust DLL and can create live sessions.
- The Rust backend currently uses a ConPTY-only Windows path.
- On non-Windows builds, or when cgo is unavailable, `internal/termcore` falls back to a stub error path.

## Prerequisites

Expected local tooling:

- Go
- Rust with `cargo`
- Windows PowerShell
- the workspace-local C toolchain in `tools\llvm-mingw\bin`
- system `ssh` on `PATH` for SSH sessions

## Workspace Layout

- `cmd/gorustterm/`: executable entrypoint
- `internal/app/`: startup path, runtime reporting, live mode, tabs, search, launcher, diagnostics, PuTTY import
- `internal/config/`: defaults and persisted app config loading
- `internal/render/`: ANSI frame renderer used by smoke and live paths
- `internal/session/`: session model and JSON file store
- `internal/ssh/`: system `ssh` command builder
- `internal/termcore/`: Go cgo bridge and platform stubs
- `rust-core/`: Rust terminal runtime and exported C ABI
- `docs/`: focused implementation notes and setup docs
- `scripts/`: local build, smoke-test, and packaging helpers
- `tools/llvm-mingw/`: workspace-local GNU toolchain for Windows cgo
- `.github/workflows/`: CI and release pipelines

## Build

Use the scripted build so the Rust DLL is compiled, the GNU import library is regenerated, and the Go binary is linked with cgo:

```powershell
.\scripts\build.ps1
```

The build writes artifacts to `build\debug\`.

## Smoke Test

```powershell
.\scripts\smoke-test.ps1
```

The smoke test validates the scaffold startup output, persisted session store, rendered frame artifact, and `runtime-check.json`. When the runtime cannot create an interactive session in a non-interactive environment, the startup path degrades to a diagnostic-only verification instead of failing the build.

## Tests

```powershell
.\scripts\test.ps1
```

The test script builds the Rust DLL first, exposes it on `PATH` for `go test`, and uses workspace-local Go cache directories so verification does not depend on machine-global state.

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

Live shortcuts:

- `Ctrl+T`: open a new tab using the active session definition
- `Ctrl+W`: close the active tab
- `Ctrl+Tab`: next tab
- `Ctrl+Shift+Tab`: previous tab
- `Ctrl+F`: search scrollback
- `F3` / `Shift+F3`: next / previous search match
- `Shift+PgUp` / `Shift+PgDn`: page scrollback
- `Shift+Drag`: select and copy text
- right click: paste clipboard contents
- `Ctrl+C`: exit live mode
- on disconnected SSH tabs: `R` reconnects and `Q` closes the tab

## Config

The app creates `build\debug\config.json` on first run.

Supported user-facing keys:

- `theme`: `ocean`, `amber`, or `forest`
- `scrollback`
- `font.face`, `font.width`, `font.height`, `font.weight`
- `mouse.right_click_paste`, `mouse.shift_select`
- `ssh.default_port`

## Runtime Report

The app writes `build\debug\runtime-check.json` on startup. It records the Rust core version, whether startup verification could create a session, whether a command-session probe was used, the verification note, theme/font metadata, and snapshot dimensions.

## Packaging

```powershell
.\scripts\package.ps1
```

This produces `build\package\kerminal-windows-amd64.zip`.

## Generated Files

Runtime artifacts under `build\debug\` include:

- `sessions.json`: saved local and SSH sessions
- `config.json`: persisted app config
- `app-state.json`: startup-banner state
- `last-frame.ansi`: latest rendered startup frame or fallback diagnostic frame
- `runtime-check.json`: structured startup verification report
- `reports\error-*.log` and `reports\panic-*.log`: fatal diagnostic reports

## Project Docs

- setup and usage: `docs/setup-and-usage.md`
- runtime bootstrap troubleshooting: `docs/troubleshooting.md`
- roadmap: `IMPLEMENTATION_PLAN.md`
- design review: `DESIGN_REVIEW.md`
- active checklist: `PROJECT_CHECKLIST.md`
- FFI notes: `docs/ffi-contract.md`
- target product spec: `kerminal-tech-spec.md`
