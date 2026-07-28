# FFI Contract Sketch

The first Rust-to-Go boundary should stay intentionally small.

## Goals

- Opaque session handles managed by Rust.
- Plain C-compatible exports on the Rust side.
- No GUI or renderer handles crossing the boundary.
- A cgo-backed Go bridge on Windows that links against the Rust DLL via a GNU import library.
- A clean failure mode on non-Windows or non-cgo builds through the Go stub runtime.

## Current Surface

Core ABI version: `5`.

- `gort_core_version`
- `gort_session_new`
- `gort_session_new_with_command`
- `gort_session_resize`
- `gort_session_write_input`
- `gort_session_snapshot`
- `gort_session_drain_scrollback`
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

`gort_session_snapshot` splits into fixed-size metadata plus caller-provided
cell buffers:

```c
int32_t gort_session_snapshot(GortSessionHandle* handle,
                              GortSnapshotMeta* meta,
                              uint32_t* out_chars,
                              uint32_t* out_fg,
                              uint32_t* out_bg,
                              uint16_t* out_attrs,
                              uint8_t* out_widths,
                              uintptr_t cell_cap);
```

`GortSnapshotMeta` carries dimensions, cursor state, running state and exit
code, and a bounded (512-byte) preview of recent shell output.

The cell grid travels through the five parallel arrays, each of which must have
room for `cell_cap` entries. It has **no size ceiling**: the caller sizes the
buffers.

- `out_chars` holds full Unicode codepoints, one per cell.
- `out_widths` reports column occupancy: `GORT_WIDTH_NARROW` (1),
  `GORT_WIDTH_WIDE` (2) for the leading column of a double-width character, and
  `GORT_WIDTH_CONT` (0) for the column it occupies. **Consumers must skip
  continuation cells** or the character renders twice and shifts the row.

A short buffer is not an error. The call returns `0`, sets `meta.cells_len` to
`0`, and reports the required size in `meta.cells_needed`; the caller grows its
buffers and calls again. The Go bridge reuses its buffers across calls so the
render loop does not allocate per frame.

## Scrollback

The core retains rows that scroll off the top of the screen; it does not
reconstruct them from sampled screen state. Capture happens at two sites:
`scroll_up`, and `resize` when a shrinking grid drops rows from the top.
In-screen edits (`delete_lines`, `insert_lines`) are not captured.

```c
typedef struct GortDrainMeta {
    uint32_t lines_written;
    uint32_t chars_written;
    uint32_t chars_needed;   /* next queued line, if it alone did not fit */
    uint32_t lines_pending;  /* still queued after this call */
    uint32_t dropped;        /* lost to queue overflow since last drain */
} GortDrainMeta;

int32_t gort_session_drain_scrollback(GortSessionHandle* handle,
                                      GortDrainMeta* meta,
                                      uint32_t* out_chars,
                                      uint32_t* out_line_lengths,
                                      uintptr_t chars_cap,
                                      uintptr_t lines_cap);
```

Drain removes what it returns. Lines are flattened codepoints concatenated into
`out_chars`, with `out_line_lengths[i]` giving line `i`'s length. As many whole
lines as fit are written and the rest stay queued, so callers loop while
`lines_pending` is non-zero. A single line larger than `chars_cap` writes
nothing and reports `chars_needed`, the same grow-and-retry contract the
snapshot call uses. Wide-character continuation cells and trailing blanks are
already removed, so the caller receives finished text.

The queue is bounded (`HISTORY_LIMIT`). Overflow drops the oldest rows and
reports the count in `dropped`, so a consumer that falls behind learns about
the loss rather than silently missing output.

## Alternate Screen

`?1049`, `?1047`, and `?47` switch to a second grid, saving and restoring the
primary grid, cursor, and style. **Scrollback is not captured while the
alternate screen is active**, so full-screen programs do not flood history with
redraw frames.

## Current Runtime Notes

- The Rust backend is Windows-only today.
- Session creation now uses a ConPTY-only Windows backend.
- The snapshot is diagnostic data for the current smoke path, not a stable renderer-facing screen model yet.
- Combining marks (U+0300 block, variation selectors, zero-width joiners) are
  dropped rather than transported. The one-codepoint-per-cell transport cannot
  carry them. They consume no column, so rows stay aligned; precomposed forms
  such as U+00E9 are unaffected.

## Near-Term Expansion

The next exports should cover:

- richer cursor and attribute state
- styled cell attributes on top of the current VT parser
- evented output or damage tracking
- explicit error reporting instead of small integer status codes

Once the ABI is stable, generate and version the public header from the Rust crate rather than maintaining it by hand.

