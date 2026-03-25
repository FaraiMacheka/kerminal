# GoRustTerm

GoRustTerm is a starter scaffold for a cross-platform terminal emulator that uses Go for the desktop application shell and Rust for the terminal core.

## Workspace Layout

- `cmd/gorustterm/`: application entrypoint
- `internal/app/`: app bootstrap and wiring
- `internal/config/`: config loading and defaults
- `internal/session/`: session model and storage
- `internal/ssh/`: system `ssh` command assembly
- `internal/termcore/`: Go cgo bridge for the Rust library
- `rust-core/`: Rust `cdylib` terminal core
- `tools/llvm-mingw/`: workspace-local GNU C toolchain for Go/cgo on Windows
- `docs/`: implementation notes
- `scripts/`: local build helpers

## Current State

This repository is scaffolded, not feature complete. The current code proves:

- the Go application structure
- the Rust shared library layout
- a narrow cgo bridge for version lookup, resize, and snapshot lifecycle calls
- a workspace-local LLVM-MinGW toolchain that can build cgo code
- session model and config placeholders

## Build

Use the scripted entrypoint so the Rust DLL is built, a GNU import library is generated, and the Go binary is linked with cgo:

```powershell
.\scripts\build.ps1
```

Artifacts are written to `build\debug\`.

If you need the C compiler in your current shell for direct cgo work, run:

```powershell
. .\scripts\use-c-toolchain.ps1
```

## Current FFI Surface

The Go app currently validates these Rust exports through cgo:

- `gort_core_version`
- `gort_session_new`
- `gort_session_resize`
- `gort_session_snapshot`
- `gort_session_free`
