# FFI Contract Sketch

The first Rust-to-Go boundary should stay intentionally small.

## Goals

- Opaque session handles managed by Rust.
- Plain C-compatible exports on the Rust side.
- No GUI or renderer handles crossing the boundary.
- A cgo-backed Go bridge on Windows that links against the Rust DLL via a GNU import library.
- A clean failure mode on non-Windows or non-cgo builds through the Go stub runtime.

## Current Surface

Core ABI version: `3`.

- `gort_core_version`
- `gort_session_new`
- `gort_session_new_with_command`
- `gort_session_resize`
- `gort_session_write_input`
- `gort_session_snapshot`
- `gort_session_free`
- `gort_last_error_message`

## Bootstrap Error Reporting

When `gort_session_new` / `gort_session_new_with_command` return a null handle, the
core records the failing stage and OS error code. `gort_last_error_message(buf, cap)`
copies a human-readable message (UTF-8, not NUL-terminated) into `buf` up to `cap`
bytes and returns the full message length; a return value greater than `cap` means
the message was truncated. It returns `0` when no failure has been recorded since the
last successful session creation. The Go bridge calls this on a null handle so callers
see e.g. `CreateProcessW failed (os error 87)` instead of a bare "nil handle", and the
detail is persisted into `build\debug\runtime-check.json` under `verification`.

## Snapshot Shape

The current snapshot includes:

- dimensions
- cursor state
- running state and exit code
- a bounded preview of recent shell output
- a fixed-size terminal cell buffer with exported foreground color, background color, and attribute bits

## Current Runtime Notes

- The Rust backend is Windows-only today.
- Session creation now uses a ConPTY-only Windows backend.
- The snapshot is diagnostic data for the current smoke path, not a stable renderer-facing screen model yet.
- Non-ASCII cell content is currently downgraded to `?` in the exported fixed-size cell buffer.

## Near-Term Expansion

The next exports should cover:

- richer cursor and attribute state
- styled cell attributes on top of the current VT parser
- evented output or damage tracking
- explicit error reporting instead of small integer status codes

Once the ABI is stable, generate and version the public header from the Rust crate rather than maintaining it by hand.

