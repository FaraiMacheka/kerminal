# Unicode and Grid Size Fix — Design

Date: 2026-07-28
Status: approved

## Problem

Three user-visible terminal defects share one root cause.

`GortSnapshot` is a fixed-size `#[repr(C)]` struct whose cell arrays are
`[u8; 4096]`. A `u8` cannot hold a Unicode codepoint, and 4096 cells cannot
hold a modern console grid.

1. **Non-ASCII characters render as `?`.** `snapshot_cells` in
   `rust-core/src/lib.rs` replaces any non-ASCII cell with `b'?'` because the
   transport is a byte array. Box-drawing, accented Latin, CJK, emoji, and
   powerline prompt glyphs are all destroyed.
2. **Large consoles blank out below row ~34.** The flattened grid is truncated
   to `CELL_LIMIT` (4096) while `cell_rows`/`cell_cols` still report the true
   size, so `render.ANSI` pads the missing tail with spaces. A 120x40 console
   (4800 cells) or a maximized window (~200x50 = 10,000 cells) loses the bottom
   of the screen permanently.
3. **Chunk-boundary UTF-8 corruption.** The ConPTY reader thread reads 1024-byte
   chunks and `VtParser::feed` calls `String::from_utf8_lossy` on each chunk
   independently. A multi-byte sequence straddling a chunk boundary is replaced
   with U+FFFD before it reaches the grid — roughly one corrupted character per
   KB of non-ASCII output. Fixing transport alone would leave this in place.

## Decisions

Two design forks were resolved before implementation.

**Buffer model: caller-provided buffers.** Go allocates the cell arrays and
passes pointers plus a capacity; Rust fills them and reports the size required.
Rejected alternatives: Rust-owned buffers with a `free` call (adds a lifetime
contract and a leak risk on error paths) and a larger fixed struct (retains a
ceiling and memcpys ~900KB at 30Hz).

**Wide characters: inline width table, no new dependency.** A hand-rolled East
Asian Wide/Fullwidth plus common-emoji range check in Rust. Rejected
alternatives: the `unicode-width` crate (costs `rust-core` its current
zero-dependency property) and deferring width entirely (CJK and emoji would
push the rest of each line out of alignment).

This is an ABI break. The DLL and the Go binary ship as a single package, so
breaking is acceptable. **Core version goes 3 to 4.**

## ABI

`GortSnapshot` splits into a small fixed meta struct plus caller-provided cell
arrays.

```c
typedef struct GortSnapshotMeta {
    uint16_t rows, cols, cursor_row, cursor_col;
    uint8_t  cursor_visible, running;
    int32_t  exit_code;
    uint32_t preview_len;
    uint8_t  preview[512];
    uint16_t cell_rows, cell_cols;
    uint32_t cells_len;      /* cells written this call */
    uint32_t cells_needed;   /* rows*cols; > cap means caller must retry */
} GortSnapshotMeta;

int32_t gort_session_snapshot(GortSessionHandle*, GortSnapshotMeta*,
    uint32_t* chars, uint32_t* fg, uint32_t* bg,
    uint16_t* attrs, uint8_t* widths, uintptr_t cell_cap);
```

- `chars` becomes `uint32_t` and carries the full codepoint.
- `widths` is new: `1` normal, `2` wide leading, `0` continuation.
- When `cells_needed > cell_cap`, Rust writes no cells, sets `cells_needed`,
  and returns 0. The caller grows its buffers and retries once.
- `PREVIEW_LIMIT` stays 512. The preview is a diagnostic string, not a render
  source, so a fixed cap is correct there.
- `CELL_LIMIT` is deleted.

The change must land in four places in lockstep, per `docs/ffi-contract.md`:
`rust-core/src/lib.rs`, `rust-core/gorustterm_core.def`,
`internal/termcore/include/gorustterm_core.h`, and
`internal/termcore/runtime_windows.go`. The contract doc is updated to match.

## Rust changes

`Cell.ch` remains `char` and already stores the correct value; the loss is
entirely in transport and in column accounting.

- **`char_width`** — new inline function returning 0, 1, or 2 for a codepoint.
  Width 2 covers Hangul Jamo, CJK ideographs and radicals, Hangul syllables,
  CJK compatibility, vertical/fullwidth forms, and the common emoji planes.
  Width 0 covers combining marks.
- **`put_char`** — consults `char_width`. A width-2 char writes a leading cell
  plus a continuation cell marked `WIDTH_CONT`, and wraps to the next line early
  when only one column remains rather than splitting across the wrap. A width-0
  char consumes no column.
- **`clear_wide_conflict`** — blanks the other half of a double-width pair when
  a write lands on either of its columns, so an overwrite never leaves an
  orphaned leading or continuation cell.
- **`snapshot_cells`** — emits `ch as u32` with no ASCII check and no
  truncation, alongside a parallel `widths` array.
- **`VtParser`** — gains a `carry: Vec<u8>` holding an incomplete trailing byte
  sequence across `feed` calls. Decoding uses `str::from_utf8` with an explicit
  incomplete-suffix check instead of `from_utf8_lossy`. `append_output` gets the
  same treatment so the diagnostic preview stops showing replacement characters.

## Go changes

- **`termcore.Session`** — holds reusable `[]uint32`, `[]uint16`, and `[]uint8`
  buffers sized to the last observed grid, so the 30Hz render loop performs no
  steady-state allocation. Implements the grow-and-retry path.
- **`termcore.StyledCell`** — gains `Continuation bool`.
- **`render.ANSI`** — emits the leading cell of a wide pair and skips
  continuation cells. Without this every wide character would print twice and
  double-shift the line.
- **`GridLines`** reconstruction skips continuation cells, keeping scrollback,
  search, and clipboard selection correct for CJK text.

## Testing

Rust unit tests:

- a wide character occupies two grid columns and marks the second as
  continuation
- a wide character at the final column wraps instead of splitting
- a 3-byte UTF-8 sequence split across two `feed` calls decodes intact
- a grid larger than the old 4096-cell cap round-trips with no truncation

Go tests:

- the renderer emits a wide character once and skips its continuation cell
- the grow-and-retry path triggers on an undersized buffer and succeeds

Existing `internal/termcore/reliability_windows_test.go` cases must keep
passing unchanged.

## Implementation notes

Two deliberate divergences from the design as first written.

**Go carries `Continuation bool`, not `Width uint8`.** The C ABI still reports
column counts (0/1/2), which is the self-documenting choice for any future
consumer of the header. Mirroring that numbering into Go was a trap: `Width`'s
zero value would have been `WidthContinuation`, so any `StyledCell` built
without explicitly setting the field would be silently skipped by the renderer.
A pre-existing renderer test caught this immediately. The Go bridge now
converts on ingest to a boolean whose zero value is a normal cell.

**Combining marks are dropped, not merged.** The design said a width-0
character "merges into the preceding cell". Carrying that through would require
each cell to hold a string rather than a single `char`, which the
one-codepoint-per-cell transport cannot express. Combining marks are instead
discarded while still consuming no column, so rows stay aligned. Precomposed
forms (U+00E9 for `é`) are unaffected, which covers the common case; decomposed
sequences lose their accent. This is recorded in `docs/ffi-contract.md`.

## Out of scope

Deliberately excluded, tracked separately:

- scrollback loss under fast output (Go infers scrolled-off lines by diffing
  30Hz snapshots; Rust keeps no history)
- release-profile builds and shipped PDB files
- missing LICENSE file
- code signing
