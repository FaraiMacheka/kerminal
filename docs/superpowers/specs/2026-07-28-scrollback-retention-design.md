# Scrollback Retention — Design

Date: 2026-07-28
Status: approved

## Problem

Scrolled-off terminal output is lost under fast output.

`TerminalState::scroll_up` does `grid.remove(0)` and discards the row. The Rust
core keeps no history at all. Go compensates in `scrollbackBuffer.Update` by
comparing consecutive snapshots: if the previous frame's tail matches the
current frame's head at some shift, it assumes that many lines scrolled and
saves them.

That inference only holds when at most one screenful scrolls between 33ms
samples. Under `cat bigfile`, a build log, or any burst of output, many
screenfuls pass between polls and the intervening lines no longer exist
anywhere. They cannot be recovered by sampling faster, because the rows were
already dropped inside Rust.

A second defect makes any scrollback fix nearly useless on its own: the parser
has no alternate-screen support. `apply_csi` handles only `?25` (cursor
visibility); `?1049`, `?1047`, and `?47` are ignored. Once the core starts
capturing history, every `vim`, `less`, and `htop` redraw would pour into it,
evicting real output from the ring.

## Decisions

**Transport: Rust queues evictions, Go drains.** Rust captures discarded rows
into a bounded queue; Go drains it each tick and appends to its existing
`scrollbackBuffer`. Rejected: Rust owning the full ring with Go pulling windows
(search scans all history every frame, so Go would need a local cache anyway,
landing back here plus extra ABI); and keeping the Go inference with faster
polling (does not fix the defect — the rows are already gone).

**Alternate screen: implement it.** A second grid with saved cursor and style,
with scrollback capture suppressed while active. Rejected: tracking the flag
alone (TUIs would still overwrite the primary grid, so exiting `vim` would not
restore the shell view) and deferring it (one `vim` session could evict
thousands of real lines).

This adds an export. **Core version goes 4 to 5.**

## Rust changes

`TerminalState` gains:

- `history: VecDeque<Vec<Cell>>` — evicted rows awaiting drain, bounded by
  `HISTORY_LIMIT`
- `history_dropped: u32` — rows lost to overflow since the last drain, so loss
  is reported rather than silent
- `alt_grid: Option<Vec<Vec<Cell>>>`, `alt_saved_cursor`, `alt_saved_style`

Capture happens at exactly two sites, and only when `alt_grid.is_none()`:

- `scroll_up` — the row removed from the top
- `resize` — rows drained from the top when the grid shrinks; these genuinely
  scrolled off

`delete_lines` and `insert_lines` do **not** capture. They are in-screen edit
operations, not scrolling.

Alternate screen:

- `enter_alt_screen` saves the primary grid, cursor, and style, then clears
- `leave_alt_screen` restores them
- `apply_csi` handles `?1049` h/l plus legacy `?1047` and `?47`
- entering twice or leaving when inactive is a no-op

## ABI

One new export alongside the existing eight.

```c
typedef struct GortDrainMeta {
    uint32_t lines_written;
    uint32_t chars_written;
    /* Codepoints the first pending line needs, when it alone did not fit. */
    uint32_t chars_needed;
    /* Lines still queued after this call. */
    uint32_t lines_pending;
    /* Lines lost to queue overflow since the previous drain. */
    uint32_t dropped;
} GortDrainMeta;

int32_t gort_session_drain_scrollback(GortSessionHandle* handle,
                                      GortDrainMeta* meta,
                                      uint32_t* out_chars,
                                      uint32_t* out_line_lengths,
                                      uintptr_t chars_cap,
                                      uintptr_t lines_cap);
```

Lines are variable length, so the payload is flattened codepoints plus a
parallel array of per-line lengths.

Drain writes as many **whole** lines as fit and leaves the remainder queued;
the caller loops until `lines_pending` reaches 0. If a single line exceeds
`chars_cap`, nothing is written and `chars_needed` reports the requirement, so
the caller grows and retries — the same contract `gort_session_snapshot` uses.

Rust skips wide-character continuation cells and trailing blanks while
flattening, so Go receives finished text and needs no widths array.

## Go changes

- `Session.DrainScrollback() ([]string, int, error)` returns the drained lines
  and the dropped count, using buffers reused across calls.
- `scrollbackBuffer` loses its diff inference. `Update` is replaced by
  `Append(lines ...string)` for drained history and `SetCurrent(lines []string)`
  for the visible grid.
- The live tick drains before snapshotting so ordering stays correct.
- Search, selection, and view logic are unchanged.

**Targeted fix alongside:** `refreshSearch` runs per tab per tick and calls
`Combined()`, which copies the entire history every frame. This was tolerable
while scrollback stayed sparse from loss; with history now filling to the
configured 10,000 lines it becomes 10k string copies 30 times a second. It
returns early when the query is blank, which is the common case.

## Testing

Rust:

- `scroll_up` pushes the evicted row into history
- nothing is captured while the alternate screen is active
- entering the alternate screen preserves the primary grid, and leaving
  restores it
- queue overflow is bounded and increments `dropped`
- drained lines skip wide-character continuation cells
- shrinking `resize` captures the rows it drains

Go:

- `Append` respects the configured capacity
- `SetCurrent` replaces rather than accumulates

End to end, the test that matters: emit roughly 500 lines as fast as the shell
produces them through a real ConPTY session, then assert every line is present
and in order. This test fails against the current implementation.

## Out of scope

- Scrollback stays plain text, as it is today; styled history is separate work.
- No reflow on resize.
- Release-profile builds, LICENSE, and signing remain separate.
