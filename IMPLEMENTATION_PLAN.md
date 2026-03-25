# GoRustTerm Implementation Plan

## Scope

This plan turns the current product specification into an executable delivery sequence for a Go application shell backed by a Rust terminal core.

## Delivery Principles

- Keep the PTY and terminal-state engine isolated in Rust from day one.
- Keep SSH orchestration in Go unless a clear gap requires native transport later.
- Make local-shell execution and SSH execution share the same terminal session path.
- Prefer a working single-window build early over broad feature surface.

## Milestone 0: Repository and Tooling

Target duration: 3 to 5 days

Deliverables:

- Monorepo layout with Go app, Rust core, shared headers, and build scripts.
- `go build` and `cargo build` working locally.
- Generated or checked-in C header for Rust FFI.
- CI skeleton for Windows, macOS, and Linux builds.

Tasks:

- Initialize `go.mod` for the desktop application.
- Initialize `rust-core` as a `cdylib`.
- Add a thin Go FFI package that loads and calls Rust exports.
- Define shared build variables and output paths.
- Document toolchain prerequisites for each platform.

Exit criteria:

- Rust library compiles.
- Go application links against the Rust library.
- App starts and opens a window.

## Milestone 1: Local Terminal MVP

Target duration: 2 to 3 weeks

Deliverables:

- Single terminal window.
- Local shell process running inside a PTY.
- Basic keyboard input, resize handling, and scrollback.
- Cell rendering pipeline with a fallback renderer.

Tasks:

- Implement Rust session lifecycle: create, resize, write input, read screen state, destroy.
- Integrate PTY spawning and shell selection per OS.
- Add a basic terminal model in Rust using `alacritty_terminal` or equivalent.
- Build a Go-side render loop that paints rows and cursor state.
- Support UTF-8 text, ANSI colors, and a minimum viable scrollback buffer.

Exit criteria:

- `bash`, `zsh`, `pwsh`, or `cmd` can run based on platform.
- Interactive commands like `top` or `vim` are usable.
- Resizing does not corrupt the screen.

## Milestone 2: SSH Usable Release

Target duration: 3 to 4 weeks

Deliverables:

- SSH quick-connect dialog.
- Saved session CRUD.
- OpenSSH-backed remote sessions running through the same PTY/render path.
- Host, user, port, identity file, and extra args support.

Tasks:

- Define a session model and persist it in TOML.
- Add GUI flows for quick connect, save, edit, and reconnect.
- Build a Go SSH command assembler with OS-aware defaults.
- Spawn the system `ssh` command through the Rust PTY path.
- Capture exit codes and surface disconnect states in the UI.

Exit criteria:

- Remote shell sessions behave like local ones from the terminal core’s perspective.
- A saved session can be launched from the UI.
- Key-based auth works with the system `ssh`.

## Milestone 3: Compatibility and Polish

Target duration: 3 to 5 weeks

Deliverables:

- Tabs or splits.
- Mouse reporting.
- Better text shaping and font fallback.
- Themes and config loading.

Tasks:

- Add a terminal tab manager in Go.
- Improve renderer batching and cursor animation.
- Add config schema for fonts, colors, shell, and scrollback.
- Improve clipboard integration and selection behavior.
- Add search-in-scrollback and copy-on-select options.

Exit criteria:

- Multi-session workflows are stable.
- Common terminal UX expectations match mainstream emulators.

## Milestone 4: Packaging and Import

Target duration: 2 to 3 weeks

Deliverables:

- Installers or distributable archives for all target OSes.
- Session import from PuTTY export format.
- CI-generated release artifacts.

Tasks:

- Build signing and packaging scripts.
- Implement a PuTTY parser that converts exported settings into the internal session model.
- Add release smoke tests.
- Write user-facing documentation.

Exit criteria:

- Users can install and launch on supported platforms.
- Imported sessions are visible and editable.

## Cross-Cutting Work

These streams run throughout the project:

- Testing: Rust unit tests, Go unit tests, and a small PTY integration suite.
- Observability: structured logs around FFI, session lifecycle, SSH launch, and renderer timing.
- Accessibility: keyboard-first navigation and screen-reader checks in the GUI shell.
- Performance: benchmark render throughput and screen update latency before feature expansion.

## Recommended Initial File Ownership

- Go app shell: windowing, dialogs, config, session persistence, SSH command construction.
- Rust core: PTY, terminal state machine, damage tracking, and screen snapshot export.
- Shared boundary: a very small C ABI that exposes opaque session handles and plain data structs.

## First Week Execution Order

1. Lock the GUI toolkit choice and rendering approach.
2. Define the Rust FFI surface and session lifecycle.
3. Create a smoke-test app that opens a window and links Rust.
4. Add local shell PTY spawn and resize.
5. Render static and then live terminal snapshots in the Go window.
