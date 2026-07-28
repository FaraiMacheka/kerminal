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
- persisted session storage in `%APPDATA%\Kerminal\sessions.json`
- config-driven theme and console font settings in `%APPDATA%\Kerminal\config.json`
- Shift+drag copy and right-click paste in live mode
- PuTTY session import from the Windows registry
- startup banner state and crash reports under `%APPDATA%\Kerminal`, with rendered frame output and `runtime-check.json` under `build\debug\`
- Windows packaging and GitHub Actions workflows

Planned beyond the current scope:

- split panes
- richer terminal-aware mouse forwarding
- deeper clipboard and selection polish
- stronger Rust startup reliability in non-interactive verification paths

## Platform Support

The active runtime path is `windows && cgo`.

- On Windows with cgo enabled, the Go binary links against the Rust DLL and can create live sessions.
- The Rust backend prefers ConPTY on Windows and falls back to a pipe-backed session when ConPTY child startup immediately fails without output.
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

The smoke test validates the scaffold startup output, persisted session store, privacy defaults, and `runtime-check.json`. When the runtime cannot create an interactive session in a non-interactive environment, the startup path degrades to a diagnostic-only verification instead of failing the build.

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
.\build\debug\gorustterm.exe --list-sessions
.\build\debug\gorustterm.exe --save-session --name "Prod SSH" --host example.com --user alice --port 22
.\build\debug\gorustterm.exe --delete-session --name "Prod SSH"
.\build\debug\gorustterm.exe --validate-sessions
.\build\debug\gorustterm.exe --export-sessions --path .\sessions-export.json
.\build\debug\gorustterm.exe --import-sessions --path .\sessions-export.json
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

The app creates user state in `%APPDATA%\Kerminal` on first run. Set
`KERMINAL_USER_DATA_DIR` to override this path for smoke tests, CI, or portable
verification runs.

Supported user-facing keys:

- `version`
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

This produces:

- `build\package\kerminal-windows-amd64.zip`
- `build\package\kerminal-windows-amd64.zip.sha256`

The alpha package is an unsigned Windows amd64 ZIP. It includes package
metadata, the license, the user manual, the static website, release notes, and
the signing plan.

Packaging always builds with the release profile, which is optimized and
stripped. Debug symbols are never included in the archive; `package.ps1` fails
if any `.pdb` reaches the staging tree. To produce an optimized build locally
without packaging:

```powershell
.\scripts\build.ps1 -Release   # outputs to build\release\
```

Plain `.\scripts\build.ps1` remains a debug build in `build\debug\`, which is
what the test and smoke-test scripts use.

## Generated Files

Runtime artifacts under `build\debug\` include:

- `last-frame.ansi`: opt-in rendered startup frame, or fallback diagnostic frame when startup cannot verify the runtime
- `runtime-check.json`: structured startup verification report

User data under `%APPDATA%\Kerminal` includes:

- `sessions.json`: saved local and SSH sessions
- `config.json`: persisted app config
- `app-state.json`: startup-banner state
- `reports\error-*.log` and `reports\panic-*.log`: fatal diagnostic reports

Successful startup does not write `last-frame.ansi` by default because it can
contain terminal output. Set `KERMINAL_WRITE_DIAGNOSTIC_FRAMES=1` to opt into
local frame capture. Use `--bug-report-bundle --path .\kerminal-bug-report.zip`
to create a privacy-safe diagnostic bundle.

## Project Docs

- user manual: `docs/user-manual.md`
- website: `website/index.html`
- setup and usage: `docs/setup-and-usage.md`
- runtime bootstrap troubleshooting: `docs/troubleshooting.md`
- real-app hardening milestones: `docs/real-app-milestones.md`
- alpha 1 release scope: `docs/alpha-1-scope.md`
- signing plan: `docs/signing-plan.md`
- roadmap: `IMPLEMENTATION_PLAN.md`
- design review: `DESIGN_REVIEW.md`
- active checklist: `PROJECT_CHECKLIST.md`
- FFI notes: `docs/ffi-contract.md`
- target product spec: `kerminal-tech-spec.md`

## License

MIT. See `LICENSE`.
