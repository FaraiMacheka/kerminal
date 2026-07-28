# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Windows-first Go + Rust terminal prototype. Go owns startup flow, config, session definitions, the live console UI, SSH command assembly, and persisted state. Rust owns the terminal runtime (ConPTY + VT/ANSI parsing) exposed through a small C ABI and consumed from Go via cgo.

The Go module is named `gorustterm` (import paths are `gorustterm/internal/...`) even though the repo/product is "kerminal". The Rust crate is `gorustterm-core`.

`kerminal-tech-spec.md` describes a *target* cross-platform GUI terminal — it is NOT the current implementation. The checked-in code is an early console-mode prototype. Treat the spec as aspirational; trust the code and `PROJECT_CHECKLIST.md` for what actually exists.

## Build / test / run

Always use the PowerShell scripts. They set up the workspace-local C toolchain (`tools\llvm-mingw\bin`), enable cgo, regenerate the GNU import library with `dlltool`, and point Go cache/module dirs at `.gocache\` so builds don't depend on machine-global state. Running `go build` / `go test` / `cargo build` directly will fail or behave inconsistently without that environment.

```powershell
.\scripts\build.ps1        # cargo build the cdylib, regen import lib, cgo-link the Go binary into build\debug\
.\scripts\test.ps1         # cargo build the DLL, expose it on PATH, then `go test ./...`
.\scripts\smoke-test.ps1   # build then run startup verification against build\debug\ artifacts
.\scripts\package.ps1      # produce build\package\kerminal-windows-amd64.zip
```

Run a single Go test (replicate what `test.ps1` sets up, from the repo root):

```powershell
$env:PATH = "$PWD\tools\llvm-mingw\bin;$PWD\rust-core\target\debug;$env:PATH"
$env:CC = "gcc.exe"; $env:CXX = "g++.exe"; $env:CGO_ENABLED = "1"
$env:GOCACHE = "$PWD\.gocache"; $env:GOMODCACHE = "$PWD\.gocache\mod"
cargo build --manifest-path rust-core\Cargo.toml
go test ./internal/app -run TestName
```

The Rust DLL must be on `PATH` (or beside the test binary) at test time because the cgo bridge loads it at runtime.

Run the app:

```powershell
.\build\debug\gorustterm.exe            # scaffold/diagnostic startup path (app.Run)
.\build\debug\gorustterm.exe --live     # interactive console mode (app.RunLive); see README for --local/--ssh/--connect/--import-putty flags
```

## Architecture

Two entrypoints in `app`, both behind `cmd/gorustterm/main.go` (which also installs the panic→crash-report handler):

- **`app.Run()`** (`internal/app/app.go`) — non-interactive startup verification. Loads config, creates a Rust session (falling back to a `cmd.exe` command-session probe if a plain session fails), exercises resize/write/snapshot/render, and writes `runtime-check.json`. Degrades to a diagnostic-only path when the runtime can't create a session (e.g. non-interactive CI). This is what the smoke test drives.
- **`app.RunLive(opts)`** (`internal/app/live_windows.go`, Windows-only) — the interactive tabbed console: raw console input, scrollback, search, selection/clipboard, SSH reconnect. On non-Windows it's a stub returning an error (`live_stub.go`).

### The Go ↔ Rust boundary (`internal/termcore/`)

This is the critical seam. `termcore` is split by build tags:

- `runtime_windows.go` (`//go:build windows && cgo`) — the real cgo bridge. Links the Rust DLL via `#cgo LDFLAGS`, wraps the 7 C ABI exports, marshals the fixed-size `GortSnapshot` struct into Go types.
- `runtime_stub.go` (`//go:build !windows || !cgo`) — identical type surface, every method returns "unavailable". Keeps the rest of the Go code compiling and platform-agnostic.

Any change to the FFI must stay in sync across **four** places: `rust-core/src/lib.rs` (the `#[no_mangle] extern "C"` fns), `rust-core/gorustterm_core.def` (export list for the import lib), `internal/termcore/include/gorustterm_core.h` (C header cgo reads), and the Go wrapper in `runtime_windows.go`. The contract is documented in `docs/ffi-contract.md`.

Current ABI surface (core version 5): `gort_core_version`, `gort_session_new`, `gort_session_new_with_command`, `gort_session_resize`, `gort_session_write_input`, `gort_session_snapshot`, `gort_session_drain_scrollback`, `gort_session_free`, `gort_last_error_message`. Session handles are opaque (`GortSessionHandle`). On a null handle, the core records the failing Win32 stage + OS error code; `gort_last_error_message` copies that detail out and the Go bridge folds it into the returned error (see `nilHandleError`/`lastBootstrapError`).

`gort_session_snapshot` takes a fixed-size `GortSnapshotMeta` (dimensions, cursor, running state, and a `PREVIEW_LIMIT`-bounded preview string) plus five **caller-provided** parallel cell arrays: chars (`uint32` codepoints), fg, bg, attrs, and widths. The cell grid has no size ceiling — when `meta.cells_needed` exceeds the capacity passed, nothing is written and the caller grows its buffers and calls again (the Go bridge reuses buffers across frames, so the render loop does not allocate). `widths` reports column occupancy: 1 narrow, 2 wide-leading, 0 continuation; **consumers must skip continuation cells** or wide characters render twice. Combining marks are dropped by design (one codepoint per cell) but consume no column. The snapshot is still diagnostic data, not yet a stable renderer-facing screen model.

Scrollback lives in the core, not in Go. Rows evicted by `scroll_up` (and by a shrinking `resize`) are queued as flattened text; `gort_session_drain_scrollback` removes and returns them, and Go appends them to `scrollbackBuffer`. Drain before snapshotting so ordering holds. The queue is bounded and reports a `dropped` count on overflow. The alternate screen (`?1049`/`?1047`/`?47`) is supported, and **no scrollback is captured while it is active**, so TUIs do not flood history.

Adding or removing an FFI export means `scripts\build.ps1` must run before `scripts\test.ps1` — `test.ps1` does not regenerate the `dlltool` import library, so tests will fail to link with an undefined symbol until you build.

Command sessions pass argv as a NUL-separated byte payload (see `encodeCommandArgs` in `internal/termcore/command_args.go` and `parse_command_args` in Rust). `NewSession`/`NewCommandSession` retry session creation with backoff delays because ConPTY bootstrap is occasionally flaky.

### Go packages

- `internal/app/` — startup, live console loop, input routing, scrollback/search/selection, launcher prompts, PuTTY import, diagnostics, runtime reporting, crash reports.
- `internal/config/` — `config.json` load-or-create with defaults + `normalize()`; user keys: `theme`, `scrollback`, `font.*`, `mouse.*`, `ssh.default_port`.
- `internal/session/` — `Session` model (local/ssh) with `Validate()`, and the JSON `FileStore` (`file_store.go`) persisting to `sessions.json`.
- `internal/ssh/` — `Builder` assembles a system `ssh` argv from a session definition. SSH is run as a subprocess *inside* the Rust PTY, identically to a local shell — there is no native SSH client.
- `internal/render/` — turns a snapshot into an ANSI `Frame`.

### Generated/runtime files (`build\debug\`)

`sessions.json`, `config.json`, `app-state.json` (startup banner), `last-frame.ansi`, `runtime-check.json`, and `reports\error-*.log` / `panic-*.log`. These are produced at runtime — don't hand-edit them as source.

## Conventions

- Go source in `internal/app/` uses 4-space indentation (not gofmt tabs); match the file you're editing.
- Platform-specific Go code uses build tags: `windows && cgo` vs `!windows || !cgo` for the termcore bridge, and `windows` vs `!windows` for live mode. New platform-sensitive code should keep both sides of the tag compiling.
- Tests sit next to their source as `*_test.go`; the active runtime path (`windows && cgo`) is what CI exercises.
