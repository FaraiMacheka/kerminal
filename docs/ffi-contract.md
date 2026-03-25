# FFI Contract Sketch

The first Rust-to-Go boundary should stay intentionally small.

## Goals

- Opaque session handles managed by Rust.
- Plain C-compatible exports on the Rust side.
- No GUI or renderer handles crossing the boundary.
- A cgo-backed Go bridge on Windows that links against the Rust DLL via a GNU import library.

## Current Surface

- `gort_core_version`
- `gort_session_new`
- `gort_session_free`

## Near-Term Expansion

The next exports should cover:

- session resize
- input writes
- terminal snapshot reads

Once the ABI is stable, generate and version the public header from the Rust crate rather than maintaining it by hand.
