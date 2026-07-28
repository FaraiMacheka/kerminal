use std::collections::VecDeque;
use std::ffi::c_void;
use std::sync::{Arc, Mutex};

const OUTPUT_LIMIT: usize = 16384;
const PREVIEW_LIMIT: usize = 512;

/// Cell width classes carried in the snapshot `widths` array.
/// `WIDTH_CONT` marks the second column of a double-width character; the
/// renderer must skip it or the character prints twice.
const WIDTH_CONT: u8 = 0;
const WIDTH_NARROW: u8 = 1;
const WIDTH_WIDE: u8 = 2;

/// Upper bound on rows held in the pending-scrollback queue. The consumer
/// drains every frame, so this only needs to absorb bursts; it exists so a
/// stalled consumer degrades (with a reported drop count) instead of growing
/// the queue without limit.
const HISTORY_LIMIT: usize = 20_000;

const ATTR_BOLD: u16 = 1 << 0;
const ATTR_ITALIC: u16 = 1 << 1;
const ATTR_UNDERLINE: u16 = 1 << 2;
const ATTR_INVERSE: u16 = 1 << 3;
const COLOR_DEFAULT: u32 = 0xffff_ffff;

/// Last session-bootstrap failure, recorded so the Go boundary can report
/// *why* session creation returned a null handle instead of a bare nil.
struct BootstrapError {
    stage: String,
    code: i32,
}

static LAST_BOOTSTRAP_ERROR: Mutex<Option<BootstrapError>> = Mutex::new(None);

#[allow(dead_code)]
fn set_bootstrap_error(stage: &str, code: i32) {
    if let Ok(mut slot) = LAST_BOOTSTRAP_ERROR.lock() {
        *slot = Some(BootstrapError {
            stage: stage.to_string(),
            code,
        });
    }
}

#[allow(dead_code)]
fn clear_bootstrap_error() {
    if let Ok(mut slot) = LAST_BOOTSTRAP_ERROR.lock() {
        *slot = None;
    }
}

fn bootstrap_error_message() -> String {
    match LAST_BOOTSTRAP_ERROR.lock() {
        Ok(slot) => match &*slot {
            Some(err) => format!("{} failed (os error {})", err.stage, err.code),
            None => String::new(),
        },
        Err(_) => String::new(),
    }
}

#[repr(C)]
pub struct GortSessionHandle {
    opaque: *mut c_void,
}

/// Fixed-size snapshot metadata. The cell grid itself travels through
/// caller-provided buffers so it has no size ceiling; see
/// `gort_session_snapshot`.
#[repr(C)]
pub struct GortSnapshotMeta {
    rows: u16,
    cols: u16,
    cursor_row: u16,
    cursor_col: u16,
    cursor_visible: u8,
    running: u8,
    exit_code: i32,
    preview_len: u32,
    preview: [u8; PREVIEW_LIMIT],
    cell_rows: u16,
    cell_cols: u16,
    /// Cells actually written to the caller's buffers this call.
    cells_len: u32,
    /// Cells the full grid requires (`cell_rows * cell_cols`). When this
    /// exceeds the capacity the caller passed, nothing is written and the
    /// caller should grow its buffers and call again.
    cells_needed: u32,
}

/// Result of a scrollback drain. Lines are returned as flattened codepoints
/// plus a parallel array of per-line lengths.
#[repr(C)]
pub struct GortDrainMeta {
    lines_written: u32,
    chars_written: u32,
    /// Codepoints the next queued line needs, set only when that line alone
    /// exceeded the capacity offered. Zero otherwise.
    chars_needed: u32,
    /// Lines still queued after this call.
    lines_pending: u32,
    /// Lines lost to queue overflow since the previous drain.
    dropped: u32,
}

/// Returns the column count a codepoint occupies: 2 for East Asian
/// Wide/Fullwidth and the common emoji planes, 0 for combining marks, 1
/// otherwise. Deliberately a compact inline table so `rust-core` keeps its
/// zero-dependency build.
fn char_width(ch: char) -> u8 {
    let c = ch as u32;
    if is_combining(c) {
        return WIDTH_CONT;
    }
    let wide = matches!(c,
        0x1100..=0x115F   // Hangul Jamo initial consonants
        | 0x2E80..=0x303E // CJK radicals, Kangxi, CJK symbols
        | 0x3041..=0x33FF // Hiragana, Katakana, Bopomofo, CJK compatibility
        | 0x3400..=0x4DBF // CJK unified ideographs extension A
        | 0x4E00..=0x9FFF // CJK unified ideographs
        | 0xA000..=0xA4CF // Yi syllables
        | 0xAC00..=0xD7A3 // Hangul syllables
        | 0xF900..=0xFAFF // CJK compatibility ideographs
        | 0xFE10..=0xFE19 // vertical forms
        | 0xFE30..=0xFE6F // CJK compatibility forms
        | 0xFF00..=0xFF60 // fullwidth forms
        | 0xFFE0..=0xFFE6 // fullwidth signs
        | 0x1F300..=0x1F64F // emoji, pictographs, emoticons
        | 0x1F900..=0x1F9FF // supplemental symbols and pictographs
        | 0x20000..=0x2FFFD // CJK extension B and beyond
        | 0x30000..=0x3FFFD
    );
    if wide {
        WIDTH_WIDE
    } else {
        WIDTH_NARROW
    }
}

/// Combining marks attach to the preceding character and occupy no column.
fn is_combining(c: u32) -> bool {
    matches!(c,
        0x0300..=0x036F   // combining diacritical marks
        | 0x1AB0..=0x1AFF // combining diacritical marks extended
        | 0x1DC0..=0x1DFF // combining diacritical marks supplement
        | 0x20D0..=0x20FF // combining marks for symbols
        | 0xFE00..=0xFE0F // variation selectors
        | 0xFE20..=0xFE2F // combining half marks
        | 0x200B..=0x200F // zero-width space/joiners and marks
    )
}

fn trim_from_start_to_boundary(text: &mut String, max_len: usize) {
    if text.len() <= max_len {
        return;
    }

    let mut start = text.len() - max_len;
    while !text.is_char_boundary(start) && start < text.len() {
        start += 1;
    }
    text.drain(..start);
}

fn tail_at_boundary(text: &str, max_len: usize) -> &str {
    if text.len() <= max_len {
        return text;
    }

    let mut start = text.len() - max_len;
    while !text.is_char_boundary(start) && start < text.len() {
        start += 1;
    }
    &text[start..]
}

fn parse_command_args(data: *const u8, len: usize) -> Option<Vec<String>> {
    if data.is_null() || len == 0 {
        return None;
    }

    let payload = unsafe { std::slice::from_raw_parts(data, len) };
    let mut args = Vec::new();
    for part in payload.split(|byte| *byte == 0) {
        if part.is_empty() {
            continue;
        }
        args.push(std::str::from_utf8(part).ok()?.to_string());
    }

    if args.is_empty() {
        None
    } else {
        Some(args)
    }
}

fn quote_windows_arg(arg: &str) -> String {
    if arg.is_empty() {
        return "\"\"".to_string();
    }
    if !arg.bytes().any(|byte| matches!(byte, b' ' | b'\t' | b'\"')) {
        return arg.to_string();
    }

    let mut quoted = String::from("\"");
    let mut backslashes = 0_usize;
    for ch in arg.chars() {
        match ch {
            '\\' => backslashes += 1,
            '\"' => {
                quoted.push_str(&"\\".repeat(backslashes * 2 + 1));
                quoted.push('\"');
                backslashes = 0;
            }
            _ => {
                if backslashes > 0 {
                    quoted.push_str(&"\\".repeat(backslashes));
                    backslashes = 0;
                }
                quoted.push(ch);
            }
        }
    }
    if backslashes > 0 {
        quoted.push_str(&"\\".repeat(backslashes * 2));
    }
    quoted.push('\"');
    quoted
}

fn command_line_from_args(args: &[String]) -> String {
    args.iter()
        .map(|arg| quote_windows_arg(arg))
        .collect::<Vec<_>>()
        .join(" ")
}

/// Decodes `chunk` as UTF-8, invoking `emit` for each character. Bytes forming
/// an incomplete trailing sequence are returned so the caller can prepend them
/// to the next chunk; without this, a multi-byte character split across a read
/// boundary is destroyed. Genuinely invalid bytes become U+FFFD.
fn decode_utf8_stream<F: FnMut(char)>(carry: &mut Vec<u8>, chunk: &[u8], mut emit: F) {
    let mut combined: Vec<u8>;
    let mut rest: &[u8] = if carry.is_empty() {
        chunk
    } else {
        combined = std::mem::take(carry);
        combined.extend_from_slice(chunk);
        &combined
    };

    loop {
        match std::str::from_utf8(rest) {
            Ok(text) => {
                text.chars().for_each(&mut emit);
                return;
            }
            Err(err) => {
                let valid_up_to = err.valid_up_to();
                if valid_up_to > 0 {
                    // Safe: `from_utf8` reported this prefix as valid.
                    let text = unsafe { std::str::from_utf8_unchecked(&rest[..valid_up_to]) };
                    text.chars().for_each(&mut emit);
                }
                match err.error_len() {
                    // Incomplete tail (at most 3 bytes) - carry to next chunk.
                    None => {
                        carry.extend_from_slice(&rest[valid_up_to..]);
                        return;
                    }
                    Some(bad) => {
                        emit('\u{FFFD}');
                        rest = &rest[valid_up_to + bad..];
                    }
                }
            }
        }
    }
}

fn append_output(shared: &Arc<Mutex<String>>, carry: &mut Vec<u8>, chunk: &[u8]) {
    let mut text = String::with_capacity(chunk.len());
    decode_utf8_stream(carry, chunk, |ch| text.push(ch));
    if text.is_empty() {
        return;
    }
    if let Ok(mut output) = shared.lock() {
        output.push_str(&text);
        trim_from_start_to_boundary(&mut output, OUTPUT_LIMIT);
    }
}

#[derive(Clone, Copy)]
struct Cursor {
    row: usize,
    col: usize,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct Style {
    fg: u32,
    bg: u32,
    attrs: u16,
}

impl Style {
    fn default() -> Self {
        Self {
            fg: COLOR_DEFAULT,
            bg: COLOR_DEFAULT,
            attrs: 0,
        }
    }
}

#[derive(Clone, Copy)]
struct Cell {
    ch: char,
    style: Style,
    /// `WIDTH_NARROW`, `WIDTH_WIDE` for the leading half of a double-width
    /// character, or `WIDTH_CONT` for the column it occupies.
    width: u8,
}

impl Cell {
    fn blank() -> Self {
        Self {
            ch: ' ',
            style: Style::default(),
            width: WIDTH_NARROW,
        }
    }

    /// The trailing column of a double-width character. Carries no glyph.
    fn continuation(style: Style) -> Self {
        Self {
            ch: ' ',
            style,
            width: WIDTH_CONT,
        }
    }
}

fn ansi_16_color(code: usize, bright: bool) -> u32 {
    let palette = if bright {
        [0x555555, 0xff5555, 0x55ff55, 0xffff55, 0x5555ff, 0xff55ff, 0x55ffff, 0xffffff]
    } else {
        [0x000000, 0xaa0000, 0x00aa00, 0xaa5500, 0x0000aa, 0xaa00aa, 0x00aaaa, 0xaaaaaa]
    };
    palette[code.min(7)]
}

fn ansi_256_color(code: usize) -> u32 {
    if code < 16 {
        return if code < 8 {
            ansi_16_color(code, false)
        } else {
            ansi_16_color(code - 8, true)
        };
    }
    if code < 232 {
        let idx = code - 16;
        let r = idx / 36;
        let g = (idx / 6) % 6;
        let b = idx % 6;
        let step = [0x00, 0x5f, 0x87, 0xaf, 0xd7, 0xff];
        return ((step[r] as u32) << 16) | ((step[g] as u32) << 8) | (step[b] as u32);
    }
    let gray = 8 + ((code - 232).min(23) * 10) as u32;
    (gray << 16) | (gray << 8) | gray
}

/// A flattened grid ready for transport. Parallel arrays, one entry per cell.
struct GridSnapshot {
    rows: u16,
    cols: u16,
    chars: Vec<u32>,
    fg: Vec<u32>,
    bg: Vec<u32>,
    attrs: Vec<u16>,
    widths: Vec<u8>,
}

impl GridSnapshot {
    fn empty(rows: u16, cols: u16) -> Self {
        Self {
            rows,
            cols,
            chars: Vec::new(),
            fg: Vec::new(),
            bg: Vec::new(),
            attrs: Vec::new(),
            widths: Vec::new(),
        }
    }
}

#[derive(Clone)]
struct TerminalState {
    rows: usize,
    cols: usize,
    cursor: Cursor,
    saved_cursor: Cursor,
    cursor_visible: bool,
    pending_wrap: bool,
    style: Style,
    grid: Vec<Vec<Cell>>,
    /// Rows that have scrolled off the top, awaiting drain by the consumer,
    /// already flattened to codepoints and trimmed. Storing text rather than
    /// full `Cell` rows keeps a queued row proportional to its content instead
    /// of to the terminal width. Bridging the poll interval only needs a few
    /// frames' worth, but the queue is bounded so a stalled consumer degrades
    /// rather than growing without limit.
    history: VecDeque<Vec<u32>>,
    /// Rows lost to `history` overflow since the last drain, so loss is
    /// reported to the consumer rather than happening silently.
    history_dropped: u32,
    /// Set while the alternate screen is active. Holds the primary grid so it
    /// can be restored when a full-screen program exits. Scrollback is not
    /// captured while this is `Some`.
    alt_grid: Option<Vec<Vec<Cell>>>,
    alt_saved_cursor: Cursor,
    alt_saved_style: Style,
}

impl TerminalState {
    fn new(rows: u16, cols: u16) -> Self {
        let rows = rows.max(1) as usize;
        let cols = cols.max(1) as usize;
        Self {
            rows,
            cols,
            cursor: Cursor { row: 0, col: 0 },
            saved_cursor: Cursor { row: 0, col: 0 },
            cursor_visible: true,
            pending_wrap: false,
            style: Style::default(),
            grid: vec![vec![Cell::blank(); cols]; rows],
            history: VecDeque::new(),
            history_dropped: 0,
            alt_grid: None,
            alt_saved_cursor: Cursor { row: 0, col: 0 },
            alt_saved_style: Style::default(),
        }
    }

    /// Records a row that has scrolled off the top. Rows produced while the
    /// alternate screen is active are discarded: a full-screen program's
    /// redraws are not history.
    fn push_history(&mut self, row: Vec<Cell>) {
        if self.alt_grid.is_some() {
            return;
        }
        if self.history.len() >= HISTORY_LIMIT {
            self.history.pop_front();
            self.history_dropped = self.history_dropped.saturating_add(1);
        }
        self.history.push_back(Self::flatten_history_row(&row));
    }

    fn enter_alt_screen(&mut self) {
        if self.alt_grid.is_some() {
            return;
        }
        self.alt_saved_cursor = self.cursor;
        self.alt_saved_style = self.style;
        let primary = std::mem::replace(&mut self.grid, vec![vec![Cell::blank(); self.cols]; self.rows]);
        self.alt_grid = Some(primary);
        self.cursor = Cursor { row: 0, col: 0 };
        self.pending_wrap = false;
    }

    fn leave_alt_screen(&mut self) {
        let Some(primary) = self.alt_grid.take() else {
            return;
        };
        self.grid = primary;
        self.cursor = self.alt_saved_cursor;
        self.style = self.alt_saved_style;
        self.pending_wrap = false;
        // The saved grid predates any resize that happened while the
        // alternate screen was active.
        self.resize(self.rows as u16, self.cols as u16);
    }

    fn resize(&mut self, rows: u16, cols: u16) {
        let rows = rows.max(1) as usize;
        let cols = cols.max(1) as usize;

        if self.grid.len() > rows {
            // Rows removed from the top of a shrinking grid have scrolled off
            // and belong in history, same as a scroll_up eviction.
            let drain = self.grid.len() - rows;
            for evicted in self.grid.drain(..drain).collect::<Vec<_>>() {
                self.push_history(evicted);
            }
        }
        while self.grid.len() < rows {
            self.grid.push(vec![Cell::blank(); self.cols]);
        }

        for row in &mut self.grid {
            if row.len() > cols {
                row.truncate(cols);
            } else {
                row.resize(cols, Cell::blank());
            }
        }

        self.rows = rows;
        self.cols = cols;
        self.cursor.row = self.cursor.row.min(self.rows.saturating_sub(1));
        self.cursor.col = self.cursor.col.min(self.cols.saturating_sub(1));
        self.saved_cursor.row = self.saved_cursor.row.min(self.rows.saturating_sub(1));
        self.saved_cursor.col = self.saved_cursor.col.min(self.cols.saturating_sub(1));
    }

    /// Flattens the grid into parallel per-cell arrays. Characters are full
    /// Unicode codepoints and the grid is never truncated; the FFI layer is
    /// responsible for fitting the result into the caller's buffers.
    fn snapshot_cells(&self) -> GridSnapshot {
        let total = self.rows.saturating_mul(self.cols);
        let mut chars = Vec::with_capacity(total);
        let mut fg = Vec::with_capacity(total);
        let mut bg = Vec::with_capacity(total);
        let mut attrs = Vec::with_capacity(total);
        let mut widths = Vec::with_capacity(total);
        for row in &self.grid {
            for cell in row {
                chars.push(cell.ch as u32);
                fg.push(cell.style.fg);
                bg.push(cell.style.bg);
                attrs.push(cell.style.attrs);
                widths.push(cell.width);
            }
        }
        GridSnapshot {
            rows: self.rows as u16,
            cols: self.cols as u16,
            chars,
            fg,
            bg,
            attrs,
            widths,
        }
    }

    /// Flattens a queued row into codepoints, skipping wide-character
    /// continuation cells and trailing blanks so the consumer receives
    /// finished text.
    fn flatten_history_row(row: &[Cell]) -> Vec<u32> {
        let mut chars: Vec<u32> = row
            .iter()
            .filter(|cell| cell.width != WIDTH_CONT)
            .map(|cell| cell.ch as u32)
            .collect();
        while chars.last() == Some(&(' ' as u32)) {
            chars.pop();
        }
        chars
    }

    /// Removes and returns as many whole queued rows as fit within
    /// `chars_cap` and `lines_cap`, along with the drop count. Rows that do
    /// not fit stay queued for the next call.
    ///
    /// Returns `(lines, dropped, chars_needed)`. A non-zero `chars_needed`
    /// means the next queued row alone exceeds `chars_cap` and the caller must
    /// grow its buffer; nothing was removed in that case.
    fn drain_history(&mut self, chars_cap: usize, lines_cap: usize) -> (Vec<Vec<u32>>, u32, usize) {
        let dropped = std::mem::take(&mut self.history_dropped);
        let mut lines = Vec::new();
        let mut used = 0_usize;

        while lines.len() < lines_cap {
            let Some(front) = self.history.front() else {
                break;
            };
            if used + front.len() > chars_cap {
                if lines.is_empty() && front.len() > chars_cap {
                    // A single row cannot fit; report the requirement so the
                    // caller can grow rather than stalling forever.
                    return (lines, dropped, front.len());
                }
                break;
            }
            used += front.len();
            lines.push(self.history.pop_front().expect("front checked above"));
        }

        (lines, dropped, 0)
    }

    /// Blanks the other half of a double-width pair when a write lands on
    /// either of its columns, so an overwrite never leaves an orphaned
    /// leading or continuation cell behind.
    fn clear_wide_conflict(&mut self, row: usize, col: usize) {
        if self.grid[row][col].width == WIDTH_CONT
            && col > 0
            && self.grid[row][col - 1].width == WIDTH_WIDE
        {
            self.grid[row][col - 1] = Cell::blank();
        }
        if self.grid[row][col].width == WIDTH_WIDE
            && col + 1 < self.cols
            && self.grid[row][col + 1].width == WIDTH_CONT
        {
            self.grid[row][col + 1] = Cell::blank();
        }
    }

    fn put_char(&mut self, ch: char) {
        let width = char_width(ch);
        if width == WIDTH_CONT {
            // Combining marks attach to the preceding glyph and consume no
            // column. The single-codepoint-per-cell transport cannot carry
            // them, so they are dropped rather than shifting the row.
            return;
        }

        if self.pending_wrap {
            self.pending_wrap = false;
            self.cursor.col = 0;
            self.linefeed();
        }
        if self.cursor.row >= self.rows || self.cursor.col >= self.cols {
            return;
        }

        if width == WIDTH_WIDE {
            // A double-width character never straddles the right margin; it
            // wraps to the next line whole.
            if self.cursor.col + 1 >= self.cols {
                if self.cols < 2 {
                    return;
                }
                self.cursor.col = 0;
                self.linefeed();
                if self.cursor.row >= self.rows {
                    return;
                }
            }
            let (row, col) = (self.cursor.row, self.cursor.col);
            self.clear_wide_conflict(row, col);
            self.clear_wide_conflict(row, col + 1);
            self.grid[row][col] = Cell {
                ch,
                style: self.style,
                width: WIDTH_WIDE,
            };
            self.grid[row][col + 1] = Cell::continuation(self.style);
            self.advance_cursor_by(2);
            return;
        }

        let (row, col) = (self.cursor.row, self.cursor.col);
        self.clear_wide_conflict(row, col);
        self.grid[row][col] = Cell {
            ch,
            style: self.style,
            width: WIDTH_NARROW,
        };
        self.advance_cursor();
    }

    fn advance_cursor(&mut self) {
        if self.cursor.col + 1 >= self.cols {
            self.pending_wrap = true;
        } else {
            self.cursor.col += 1;
        }
    }

    /// Advances past a glyph `n` columns wide, leaving the cursor on the last
    /// column it occupied when that reaches the right margin.
    fn advance_cursor_by(&mut self, n: usize) {
        if self.cursor.col + n >= self.cols {
            self.cursor.col = self.cols.saturating_sub(1);
            self.pending_wrap = true;
        } else {
            self.cursor.col += n;
        }
    }

    fn linefeed(&mut self) {
        self.pending_wrap = false;
        if self.cursor.row + 1 >= self.rows {
            self.scroll_up(1);
        } else {
            self.cursor.row += 1;
        }
    }

    fn reverse_index(&mut self) {
        self.pending_wrap = false;
        if self.cursor.row == 0 {
            self.scroll_down(1);
        } else {
            self.cursor.row -= 1;
        }
    }

    fn scroll_up(&mut self, count: usize) {
        for _ in 0..count.max(1) {
            if !self.grid.is_empty() {
                let evicted = self.grid.remove(0);
                self.push_history(evicted);
                self.grid.push(vec![Cell::blank(); self.cols]);
            }
        }
    }

    fn scroll_down(&mut self, count: usize) {
        for _ in 0..count.max(1) {
            if !self.grid.is_empty() {
                self.grid.pop();
                self.grid.insert(0, vec![Cell::blank(); self.cols]);
            }
        }
    }

    fn carriage_return(&mut self) {
        self.cursor.col = 0;
    }

    fn backspace(&mut self) {
        self.cursor.col = self.cursor.col.saturating_sub(1);
    }

    fn tab(&mut self) {
        let next = ((self.cursor.col / 8) + 1) * 8;
        self.cursor.col = next.min(self.cols.saturating_sub(1));
    }

    fn set_cursor(&mut self, row: usize, col: usize) {
        self.cursor.row = row.min(self.rows.saturating_sub(1));
        self.cursor.col = col.min(self.cols.saturating_sub(1));
    }

    fn move_up(&mut self, n: usize) {
        self.cursor.row = self.cursor.row.saturating_sub(n.max(1));
    }

    fn move_down(&mut self, n: usize) {
        self.cursor.row = (self.cursor.row + n.max(1)).min(self.rows.saturating_sub(1));
    }

    fn move_right(&mut self, n: usize) {
        self.cursor.col = (self.cursor.col + n.max(1)).min(self.cols.saturating_sub(1));
    }

    fn move_left(&mut self, n: usize) {
        self.cursor.col = self.cursor.col.saturating_sub(n.max(1));
    }

    fn clear_line_range(&mut self, start: usize, end: usize) {
        if self.cursor.row >= self.rows {
            return;
        }
        let start = start.min(self.cols);
        let end = end.min(self.cols);
        if start >= end {
            return;
        }
        for cell in &mut self.grid[self.cursor.row][start..end] {
            *cell = Cell::blank();
        }
    }

    fn clear_display(&mut self, mode: usize) {
        match mode {
            0 => {
                self.clear_line_range(self.cursor.col, self.cols);
                for row in (self.cursor.row + 1)..self.rows {
                    self.grid[row].fill(Cell::blank());
                }
            }
            1 => {
                self.clear_line_range(0, self.cursor.col.saturating_add(1));
                for row in 0..self.cursor.row {
                    self.grid[row].fill(Cell::blank());
                }
            }
            2 | 3 => {
                for row in &mut self.grid {
                    row.fill(Cell::blank());
                }
            }
            _ => {}
        }
    }

    fn clear_line(&mut self, mode: usize) {
        match mode {
            0 => self.clear_line_range(self.cursor.col, self.cols),
            1 => self.clear_line_range(0, self.cursor.col.saturating_add(1)),
            2 => self.clear_line_range(0, self.cols),
            _ => {}
        }
    }

    fn insert_blank_chars(&mut self, count: usize) {
        if self.cursor.row >= self.rows || self.cursor.col >= self.cols {
            return;
        }
        let count = count.max(1).min(self.cols - self.cursor.col);
        let row = &mut self.grid[self.cursor.row];
        for idx in (self.cursor.col..self.cols - count).rev() {
            row[idx + count] = row[idx];
        }
        for cell in &mut row[self.cursor.col..self.cursor.col + count] {
            *cell = Cell::blank();
        }
    }

    fn delete_chars(&mut self, count: usize) {
        if self.cursor.row >= self.rows || self.cursor.col >= self.cols {
            return;
        }
        let count = count.max(1).min(self.cols - self.cursor.col);
        let row = &mut self.grid[self.cursor.row];
        for idx in self.cursor.col..self.cols - count {
            row[idx] = row[idx + count];
        }
        for cell in &mut row[self.cols - count..self.cols] {
            *cell = Cell::blank();
        }
    }

    fn erase_chars(&mut self, count: usize) {
        if self.cursor.row >= self.rows || self.cursor.col >= self.cols {
            return;
        }
        let count = count.max(1).min(self.cols - self.cursor.col);
        for cell in &mut self.grid[self.cursor.row][self.cursor.col..self.cursor.col + count] {
            *cell = Cell::blank();
        }
    }

    fn insert_lines(&mut self, count: usize) {
        if self.cursor.row >= self.rows {
            return;
        }
        let count = count.max(1).min(self.rows - self.cursor.row);
        for _ in 0..count {
            self.grid.insert(self.cursor.row, vec![Cell::blank(); self.cols]);
            self.grid.pop();
        }
    }

    fn delete_lines(&mut self, count: usize) {
        if self.cursor.row >= self.rows {
            return;
        }
        let count = count.max(1).min(self.rows - self.cursor.row);
        for _ in 0..count {
            self.grid.remove(self.cursor.row);
            self.grid.push(vec![Cell::blank(); self.cols]);
        }
    }

    fn save_cursor(&mut self) {
        self.saved_cursor = self.cursor;
    }

    fn restore_cursor(&mut self) {
        self.cursor = self.saved_cursor;
        self.cursor.row = self.cursor.row.min(self.rows.saturating_sub(1));
        self.cursor.col = self.cursor.col.min(self.cols.saturating_sub(1));
    }

    fn apply_sgr(&mut self, params: &[usize]) {
        let params = if params.is_empty() { &[0][..] } else { params };
        let mut idx = 0;
        while idx < params.len() {
            match params[idx] {
                0 => self.style = Style::default(),
                1 => self.style.attrs |= ATTR_BOLD,
                3 => self.style.attrs |= ATTR_ITALIC,
                4 => self.style.attrs |= ATTR_UNDERLINE,
                7 => self.style.attrs |= ATTR_INVERSE,
                22 => self.style.attrs &= !ATTR_BOLD,
                23 => self.style.attrs &= !ATTR_ITALIC,
                24 => self.style.attrs &= !ATTR_UNDERLINE,
                27 => self.style.attrs &= !ATTR_INVERSE,
                30..=37 => self.style.fg = ansi_16_color(params[idx] - 30, false),
                39 => self.style.fg = COLOR_DEFAULT,
                40..=47 => self.style.bg = ansi_16_color(params[idx] - 40, false),
                49 => self.style.bg = COLOR_DEFAULT,
                90..=97 => self.style.fg = ansi_16_color(params[idx] - 90, true),
                100..=107 => self.style.bg = ansi_16_color(params[idx] - 100, true),
                38 | 48 => {
                    let is_fg = params[idx] == 38;
                    let Some(mode) = params.get(idx + 1).copied() else { break; };
                    match mode {
                        5 => {
                            let Some(color) = params.get(idx + 2).copied() else { break; };
                            if is_fg {
                                self.style.fg = ansi_256_color(color);
                            } else {
                                self.style.bg = ansi_256_color(color);
                            }
                            idx += 2;
                        }
                        2 => {
                            let (Some(r), Some(g), Some(b)) = (
                                params.get(idx + 2).copied(),
                                params.get(idx + 3).copied(),
                                params.get(idx + 4).copied(),
                            ) else { break; };
                            let color = (((r.min(255)) as u32) << 16) | (((g.min(255)) as u32) << 8) | ((b.min(255)) as u32);
                            if is_fg {
                                self.style.fg = color;
                            } else {
                                self.style.bg = color;
                            }
                            idx += 4;
                        }
                        _ => {}
                    }
                }
                _ => {}
            }
            idx += 1;
        }
    }
}

enum ParseState {
    Ground,
    Escape,
    Csi {
        private: bool,
        params: Vec<usize>,
        current: Option<usize>,
    },
    Osc,
    OscEscape,
}

struct VtParser {
    state: ParseState,
    /// Bytes of an incomplete UTF-8 sequence held over from the previous
    /// `feed` call, so characters split across read boundaries survive.
    carry: Vec<u8>,
}
impl VtParser {
    fn new() -> Self {
        Self {
            state: ParseState::Ground,
            carry: Vec::new(),
        }
    }

    fn feed(&mut self, term: &mut TerminalState, bytes: &[u8]) {
        // Decode into a buffer first so `self` is free to borrow mutably while
        // feeding characters through the state machine.
        let mut decoded = Vec::with_capacity(bytes.len());
        decode_utf8_stream(&mut self.carry, bytes, |ch| decoded.push(ch));
        for ch in decoded {
            self.feed_char(term, ch);
        }
    }

    fn feed_char(&mut self, term: &mut TerminalState, ch: char) {
        match &mut self.state {
            ParseState::Ground => match ch {
                '\u{1b}' => self.state = ParseState::Escape,
                '\r' => term.carriage_return(),
                '\n' | '\u{000b}' | '\u{000c}' => term.linefeed(),
                '\u{0008}' => term.backspace(),
                '\t' => term.tab(),
                c if c.is_control() => {}
                c => term.put_char(c),
            },
            ParseState::Escape => match ch {
                '[' => {
                    self.state = ParseState::Csi {
                        private: false,
                        params: Vec::new(),
                        current: None,
                    }
                }
                ']' => self.state = ParseState::Osc,
                '7' => {
                    term.save_cursor();
                    self.state = ParseState::Ground;
                }
                '8' => {
                    term.restore_cursor();
                    self.state = ParseState::Ground;
                }
                'D' => {
                    term.linefeed();
                    self.state = ParseState::Ground;
                }
                'E' => {
                    term.linefeed();
                    term.carriage_return();
                    self.state = ParseState::Ground;
                }
                'M' => {
                    term.reverse_index();
                    self.state = ParseState::Ground;
                }
                'c' => {
                    *term = TerminalState::new(term.rows as u16, term.cols as u16);
                    self.state = ParseState::Ground;
                }
                _ => self.state = ParseState::Ground,
            },
            ParseState::Csi {
                private,
                params,
                current,
            } => match ch {
                '?' if params.is_empty() && current.is_none() => *private = true,
                '0'..='9' => {
                    let digit = ch as usize - '0' as usize;
                    let next = current.unwrap_or(0).saturating_mul(10).saturating_add(digit);
                    *current = Some(next);
                }
                ';' => {
                    params.push(current.take().unwrap_or(0));
                }
                final_byte if ('@'..='~').contains(&final_byte) => {
                    if current.is_some() || params.is_empty() {
                        params.push(current.take().unwrap_or(0));
                    }
                    Self::apply_csi(term, *private, params, final_byte);
                    self.state = ParseState::Ground;
                }
                _ => self.state = ParseState::Ground,
            },
            ParseState::Osc => match ch {
                '\u{0007}' => self.state = ParseState::Ground,
                '\u{1b}' => self.state = ParseState::OscEscape,
                _ => {}
            },
            ParseState::OscEscape => {
                self.state = ParseState::Ground;
                if ch != '\\' {
                    self.feed_char(term, ch);
                }
            }
        }
    }

    fn param(params: &[usize], idx: usize, default: usize) -> usize {
        match params.get(idx).copied().unwrap_or(0) {
            0 => default,
            value => value,
        }
    }

    fn apply_csi(term: &mut TerminalState, private: bool, params: &[usize], final_byte: char) {
        match (private, final_byte) {
            (false, 'A') => term.move_up(Self::param(params, 0, 1)),
            (false, 'B') => term.move_down(Self::param(params, 0, 1)),
            (false, 'C') => term.move_right(Self::param(params, 0, 1)),
            (false, 'D') => term.move_left(Self::param(params, 0, 1)),
            (false, 'E') => {
                term.move_down(Self::param(params, 0, 1));
                term.carriage_return();
            }
            (false, 'F') => {
                term.move_up(Self::param(params, 0, 1));
                term.carriage_return();
            }
            (false, 'G') => term.set_cursor(term.cursor.row, Self::param(params, 0, 1).saturating_sub(1)),
            (false, 'H') | (false, 'f') => {
                let row = Self::param(params, 0, 1).saturating_sub(1);
                let col = Self::param(params, 1, 1).saturating_sub(1);
                term.set_cursor(row, col);
            }
            (false, 'J') => term.clear_display(params.first().copied().unwrap_or(0)),
            (false, 'K') => term.clear_line(params.first().copied().unwrap_or(0)),
            (false, 'L') => term.insert_lines(Self::param(params, 0, 1)),
            (false, 'M') => term.delete_lines(Self::param(params, 0, 1)),
            (false, 'P') => term.delete_chars(Self::param(params, 0, 1)),
            (false, 'X') => term.erase_chars(Self::param(params, 0, 1)),
            (false, '@') => term.insert_blank_chars(Self::param(params, 0, 1)),
            (false, 'S') => term.scroll_up(Self::param(params, 0, 1)),
            (false, 'T') => term.scroll_down(Self::param(params, 0, 1)),
            (false, 'd') => term.set_cursor(Self::param(params, 0, 1).saturating_sub(1), term.cursor.col),
            (false, 'm') => term.apply_sgr(params),
            (false, 's') => term.save_cursor(),
            (false, 'u') => term.restore_cursor(),
            (true, 'h') => {
                if params.contains(&25) {
                    term.cursor_visible = true;
                }
                // 1049 is the modern alternate screen; 1047 and 47 are the
                // legacy forms still emitted by older programs.
                if params.contains(&1049) || params.contains(&1047) || params.contains(&47) {
                    term.enter_alt_screen();
                }
            }
            (true, 'l') => {
                if params.contains(&25) {
                    term.cursor_visible = false;
                }
                if params.contains(&1049) || params.contains(&1047) || params.contains(&47) {
                    term.leave_alt_screen();
                }
            }
            _ => {}
        }
    }
}

#[cfg(windows)]
mod platform {
    use super::{append_output, clear_bootstrap_error, command_line_from_args, parse_command_args, set_bootstrap_error, tail_at_boundary, Arc, GortDrainMeta, GortSessionHandle, GortSnapshotMeta, GridSnapshot, Mutex, PREVIEW_LIMIT, TerminalState, VtParser};
    use std::ffi::{c_void, OsStr};
    use std::mem::{size_of, zeroed};
    use std::os::windows::ffi::OsStrExt;
    use std::ptr::{null, null_mut};
    use std::thread;
    use std::time::Duration;

    type Handle = *mut c_void;
    type HpcOn = Handle;
    type Bool = i32;
    type Dword = u32;
    type SizeT = usize;
    type HResult = i32;

    const S_OK: HResult = 0;
    const STILL_ACTIVE: Dword = 259;
    const EXTENDED_STARTUPINFO_PRESENT: Dword = 0x0008_0000;
    const PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE: usize = 0x0002_0016;
    const WAIT_TIMEOUT: Dword = 258;
    const HANDLE_FLAG_INHERIT: Dword = 0x0000_0001;

    #[repr(C)]
    struct SecurityAttributes {
        n_length: Dword,
        lp_security_descriptor: *mut c_void,
        b_inherit_handle: Bool,
    }

    #[repr(C)]
    struct Coord {
        x: i16,
        y: i16,
    }

    #[repr(C)]
    struct StartupInfoW {
        cb: Dword,
        lp_reserved: *mut u16,
        lp_desktop: *mut u16,
        lp_title: *mut u16,
        dw_x: Dword,
        dw_y: Dword,
        dw_x_size: Dword,
        dw_y_size: Dword,
        dw_x_count_chars: Dword,
        dw_y_count_chars: Dword,
        dw_fill_attribute: Dword,
        dw_flags: Dword,
        w_show_window: u16,
        cb_reserved2: u16,
        lp_reserved2: *mut u8,
        h_std_input: Handle,
        h_std_output: Handle,
        h_std_error: Handle,
    }

    #[repr(C)]
    struct StartupInfoExW {
        startup_info: StartupInfoW,
        lp_attribute_list: *mut c_void,
    }

    #[repr(C)]
    struct ProcessInformation {
        h_process: Handle,
        h_thread: Handle,
        dw_process_id: Dword,
        dw_thread_id: Dword,
    }

    struct ConptySession {
        pseudo_console: HpcOn,
        process_handle: Handle,
        input_read: Handle,
        input_write: Handle,
        output_write: Handle,
        output: Arc<Mutex<String>>,
        terminal: Arc<Mutex<TerminalState>>,
    }

    struct PipeSession {
        process_handle: Handle,
        input_read: Handle,
        input_write: Handle,
        output_write: Handle,
        output: Arc<Mutex<String>>,
        terminal: Arc<Mutex<TerminalState>>,
    }

    enum Backend {
        Conpty(ConptySession),
        Pipe(PipeSession),
    }

    struct SessionState {
        rows: u16,
        cols: u16,
        backend: Backend,
    }

    #[link(name = "kernel32")]
    extern "system" {
        fn CreatePipe(read_pipe: *mut Handle, write_pipe: *mut Handle, pipe_attributes: *const c_void, size: Dword) -> Bool;
        fn ReadFile(handle: Handle, buffer: *mut c_void, bytes_to_read: Dword, bytes_read: *mut Dword, overlapped: *mut c_void) -> Bool;
        fn WriteFile(handle: Handle, buffer: *const c_void, bytes_to_write: Dword, bytes_written: *mut Dword, overlapped: *mut c_void) -> Bool;
        fn CloseHandle(handle: Handle) -> Bool;
        fn SetHandleInformation(handle: Handle, mask: Dword, flags: Dword) -> Bool;
        fn GetLastError() -> Dword;
        fn GetExitCodeProcess(process: Handle, exit_code: *mut Dword) -> Bool;
        fn TerminateProcess(process: Handle, exit_code: u32) -> Bool;
        fn WaitForSingleObject(handle: Handle, milliseconds: Dword) -> Dword;
        fn InitializeProcThreadAttributeList(attribute_list: *mut c_void, attribute_count: Dword, flags: Dword, size: *mut SizeT) -> Bool;
        fn UpdateProcThreadAttribute(
            attribute_list: *mut c_void,
            flags: Dword,
            attribute: usize,
            value: *mut c_void,
            size: SizeT,
            previous_value: *mut c_void,
            return_size: *mut SizeT,
        ) -> Bool;
        fn DeleteProcThreadAttributeList(attribute_list: *mut c_void);
        fn CreateProcessW(
            application_name: *const u16,
            command_line: *mut u16,
            process_attributes: *const c_void,
            thread_attributes: *const c_void,
            inherit_handles: Bool,
            creation_flags: Dword,
            environment: *const c_void,
            current_directory: *const u16,
            startup_info: *const StartupInfoW,
            process_information: *mut ProcessInformation,
        ) -> Bool;
    }

    #[link(name = "kernel32")]
    extern "system" {
        fn CreatePseudoConsole(size: Coord, input_read_side: Handle, output_write_side: Handle, flags: Dword, console: *mut HpcOn) -> HResult;
        fn ResizePseudoConsole(console: HpcOn, size: Coord) -> HResult;
        fn ClosePseudoConsole(console: HpcOn);
    }
    fn session_state_mut<'a>(handle: *mut GortSessionHandle) -> Option<&'a mut SessionState> {
        if handle.is_null() {
            return None;
        }

        let state_ptr = unsafe { (*handle).opaque as *mut SessionState };
        if state_ptr.is_null() {
            return None;
        }

        Some(unsafe { &mut *state_ptr })
    }

    fn wide_null(text: &str) -> Vec<u16> {
        OsStr::new(text).encode_wide().chain(Some(0)).collect()
    }

    fn application_name_for(program: &str) -> Vec<u16> {
        if program.contains('\\') || program.contains('/') || program.contains(':') {
            wide_null(program)
        } else {
            Vec::new()
        }
    }

    fn close_handle(handle: Handle) {
        if !handle.is_null() {
            unsafe {
                let _ = CloseHandle(handle);
            }
        }
    }

    fn os_error() -> i32 {
        unsafe { GetLastError() as i32 }
    }

    fn spawn_conpty_reader(output_read: Handle, shared: Arc<Mutex<String>>, terminal: Arc<Mutex<TerminalState>>) {
        let output_read = output_read as usize;
        thread::spawn(move || {
            let mut parser = VtParser::new();
            // Separate carry from the parser's: the preview string and the
            // grid decode the same bytes independently.
            let mut output_carry: Vec<u8> = Vec::new();
            let mut buf = [0_u8; 1024];
            loop {
                let mut bytes_read = 0_u32;
                let ok = unsafe {
                    ReadFile(
                        output_read as Handle,
                        buf.as_mut_ptr() as *mut c_void,
                        buf.len() as u32,
                        &mut bytes_read,
                        null_mut(),
                    )
                };
                if ok == 0 || bytes_read == 0 {
                    break;
                }
                let chunk = &buf[..bytes_read as usize];
                append_output(&shared, &mut output_carry, chunk);
                if let Ok(mut term) = terminal.lock() {
                    parser.feed(&mut term, chunk);
                }
            }
            close_handle(output_read as Handle);
        });
    }

    fn conpty_status(session: &ConptySession) -> (bool, i32) {
        let mut exit = STILL_ACTIVE;
        let ok = unsafe { GetExitCodeProcess(session.process_handle, &mut exit) };
        if ok == 0 {
            (false, -2)
        } else if exit == STILL_ACTIVE {
            (true, -1)
        } else {
            (false, exit as i32)
        }
    }

    fn pipe_status(session: &PipeSession) -> (bool, i32) {
        let mut exit = STILL_ACTIVE;
        let ok = unsafe { GetExitCodeProcess(session.process_handle, &mut exit) };
        if ok == 0 {
            (false, -2)
        } else if exit == STILL_ACTIVE {
            (true, -1)
        } else {
            (false, exit as i32)
        }
    }

    fn local_shell_candidates() -> Vec<Vec<String>> {
        let system_root = std::env::var("SystemRoot").unwrap_or_else(|_| "C:\\Windows".to_string());
        let default_cmd = std::env::var("COMSPEC")
            .unwrap_or_else(|_| "C:\\Windows\\System32\\cmd.exe".to_string());
        let default_powershell = format!("{}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe", system_root);
        let mut candidates = vec![
            vec![default_cmd, "/Q".to_string(), "/K".to_string()],
            vec![default_powershell, "-NoLogo".to_string()],
        ];
        if let Ok(pwsh) = std::env::var("ProgramFiles") {
            candidates.push(vec![
                format!("{}\\PowerShell\\7\\pwsh.exe", pwsh),
                "-NoLogo".to_string(),
            ]);
        }
        candidates
    }

    fn normalize_launch_args(args: &[String]) -> Vec<String> {
        let system_root = std::env::var("SystemRoot").unwrap_or_else(|_| "C:\\Windows".to_string());
        let default_shell = format!("{}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe", system_root);
        let default_cmd = std::env::var("COMSPEC")
            .unwrap_or_else(|_| "C:\\Windows\\System32\\cmd.exe".to_string());
        let mut launch_args = args.to_vec();
        if let Some(program) = launch_args.first_mut() {
            if program.eq_ignore_ascii_case("cmd") || program.eq_ignore_ascii_case("cmd.exe") {
                *program = default_cmd;
            } else if program.eq_ignore_ascii_case("powershell") || program.eq_ignore_ascii_case("powershell.exe") {
                *program = default_shell;
            }
        }
        launch_args
    }

    fn create_conpty_session(command: Option<&[String]>, rows: u16, cols: u16) -> Option<ConptySession> {
        let mut input_read = null_mut();
        let mut input_write = null_mut();
        let mut output_read = null_mut();
        let mut output_write = null_mut();
        let security_attributes = SecurityAttributes {
            n_length: size_of::<SecurityAttributes>() as Dword,
            lp_security_descriptor: null_mut(),
            b_inherit_handle: 1,
        };

        if unsafe { CreatePipe(&mut input_read, &mut input_write, (&security_attributes as *const SecurityAttributes).cast::<c_void>(), 0) } == 0 {
            set_bootstrap_error("CreatePipe(stdin)", os_error());
            return None;
        }
        if unsafe { CreatePipe(&mut output_read, &mut output_write, (&security_attributes as *const SecurityAttributes).cast::<c_void>(), 0) } == 0 {
            set_bootstrap_error("CreatePipe(stdout)", os_error());
            close_handle(input_read);
            close_handle(input_write);
            return None;
        }

        let mut pseudo_console = null_mut();
        let size = Coord {
            x: cols as i16,
            y: rows as i16,
        };
        let create_hr = unsafe { CreatePseudoConsole(size, input_read, output_write, 0, &mut pseudo_console) };
        if create_hr != S_OK {
            set_bootstrap_error("CreatePseudoConsole", create_hr);
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }

        let mut attr_list_size = 0_usize;
        unsafe {
            let _ = InitializeProcThreadAttributeList(null_mut(), 1, 0, &mut attr_list_size);
        }
        let mut attr_buffer = vec![0_u8; attr_list_size];
        let attr_list = attr_buffer.as_mut_ptr() as *mut c_void;
        if unsafe { InitializeProcThreadAttributeList(attr_list, 1, 0, &mut attr_list_size) } == 0 {
            set_bootstrap_error("InitializeProcThreadAttributeList", os_error());
            unsafe { ClosePseudoConsole(pseudo_console) };
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }

        if unsafe {
            UpdateProcThreadAttribute(
                attr_list,
                0,
                PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
                (&mut pseudo_console as *mut HpcOn).cast::<c_void>(),
                std::mem::size_of::<HpcOn>(),
                null_mut(),
                null_mut(),
            )
        } == 0
        {
            set_bootstrap_error("UpdateProcThreadAttribute", os_error());
            unsafe { DeleteProcThreadAttributeList(attr_list) };
            unsafe { ClosePseudoConsole(pseudo_console) };
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }

        let mut startup: StartupInfoExW = unsafe { zeroed() };
        startup.startup_info.cb = size_of::<StartupInfoExW>() as u32;
        startup.lp_attribute_list = attr_list;

        let mut process_info: ProcessInformation = unsafe { zeroed() };
        let launch_args = match command {
            Some(args) => args.to_vec(),
            None => {
                let system_root = std::env::var("SystemRoot").unwrap_or_else(|_| "C:\\Windows".to_string());
                vec![format!("{}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe", system_root), "-NoLogo".to_string()]
            }
        };
        let launch_args = normalize_launch_args(&launch_args);
        let application_name = application_name_for(&launch_args[0]);
        let application_name_ptr = if application_name.is_empty() {
            null()
        } else {
            application_name.as_ptr()
        };
        let command_line = command_line_from_args(&launch_args);
        let mut command_line = wide_null(&command_line);
        let created = unsafe {
            CreateProcessW(
                application_name_ptr,
                command_line.as_mut_ptr(),
                null(),
                null(),
                0,
                EXTENDED_STARTUPINFO_PRESENT,
                null(),
                null(),
                &startup.startup_info,
                &mut process_info,
            )
        };
        // Capture the spawn error before any later call can overwrite GetLastError.
        let create_process_error = if created == 0 { os_error() } else { 0 };

        unsafe { DeleteProcThreadAttributeList(attr_list) };
        drop(attr_buffer);

        if created == 0 {
            set_bootstrap_error("CreateProcessW", create_process_error);
            unsafe { ClosePseudoConsole(pseudo_console) };
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }

        close_handle(process_info.h_thread);

        let output = Arc::new(Mutex::new(String::new()));
        let terminal = Arc::new(Mutex::new(TerminalState::new(rows, cols)));
        spawn_conpty_reader(output_read, Arc::clone(&output), Arc::clone(&terminal));

        let session = ConptySession {
            pseudo_console,
            process_handle: process_info.h_process,
            input_read,
            input_write,
            output_write,
            output,
            terminal,
        };

        Some(session)
    }

    fn close_conpty_session(session: ConptySession) {
        unsafe {
            let exit_cmd = b"exit\r\n";
            let mut written = 0_u32;
            let _ = WriteFile(
                session.input_write,
                exit_cmd.as_ptr() as *const c_void,
                exit_cmd.len() as u32,
                &mut written,
                null_mut(),
            );
            let wait = WaitForSingleObject(session.process_handle, 1000);
            if wait == WAIT_TIMEOUT {
                let _ = TerminateProcess(session.process_handle, 1);
                let _ = WaitForSingleObject(session.process_handle, 1000);
            }
            close_handle(session.input_write);
            close_handle(session.input_read);
            close_handle(session.output_write);
            close_handle(session.process_handle);
            ClosePseudoConsole(session.pseudo_console);
        }
    }

    fn close_pipe_session(session: PipeSession) {
        unsafe {
            let exit_cmd = b"exit\r\n";
            let mut written = 0_u32;
            let _ = WriteFile(
                session.input_write,
                exit_cmd.as_ptr() as *const c_void,
                exit_cmd.len() as u32,
                &mut written,
                null_mut(),
            );
            let wait = WaitForSingleObject(session.process_handle, 1000);
            if wait == WAIT_TIMEOUT {
                let _ = TerminateProcess(session.process_handle, 1);
                let _ = WaitForSingleObject(session.process_handle, 1000);
            }
            close_handle(session.input_write);
            close_handle(session.input_read);
            close_handle(session.output_write);
            close_handle(session.process_handle);
        }
    }

    fn conpty_failed_immediately(session: &ConptySession) -> bool {
        thread::sleep(Duration::from_millis(80));
        let (running, exit_code) = conpty_status(session);
        if running || exit_code == 0 {
            return false;
        }
        match session.output.lock() {
            Ok(output) => output.trim().is_empty(),
            Err(_) => false,
        }
    }

    fn create_pipe_session(command: &[String], rows: u16, cols: u16) -> Option<PipeSession> {
        let mut input_read = null_mut();
        let mut input_write = null_mut();
        let mut output_read = null_mut();
        let mut output_write = null_mut();
        let security_attributes = SecurityAttributes {
            n_length: size_of::<SecurityAttributes>() as Dword,
            lp_security_descriptor: null_mut(),
            b_inherit_handle: 1,
        };

        if unsafe { CreatePipe(&mut input_read, &mut input_write, (&security_attributes as *const SecurityAttributes).cast::<c_void>(), 0) } == 0 {
            set_bootstrap_error("CreatePipe(pipe stdin)", os_error());
            return None;
        }
        if unsafe { CreatePipe(&mut output_read, &mut output_write, (&security_attributes as *const SecurityAttributes).cast::<c_void>(), 0) } == 0 {
            set_bootstrap_error("CreatePipe(pipe stdout)", os_error());
            close_handle(input_read);
            close_handle(input_write);
            return None;
        }
        if unsafe { SetHandleInformation(input_write, HANDLE_FLAG_INHERIT, 0) } == 0 {
            set_bootstrap_error("SetHandleInformation(pipe stdin)", os_error());
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }
        if unsafe { SetHandleInformation(output_read, HANDLE_FLAG_INHERIT, 0) } == 0 {
            set_bootstrap_error("SetHandleInformation(pipe stdout)", os_error());
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }

        let mut startup: StartupInfoW = unsafe { zeroed() };
        startup.cb = size_of::<StartupInfoW>() as u32;
        startup.dw_flags = 0x0000_0100;
        startup.h_std_input = input_read;
        startup.h_std_output = output_write;
        startup.h_std_error = output_write;

        let mut process_info: ProcessInformation = unsafe { zeroed() };
        let command = normalize_launch_args(command);
        let application_name = application_name_for(&command[0]);
        let application_name_ptr = if application_name.is_empty() {
            null()
        } else {
            application_name.as_ptr()
        };
        let command_line = command_line_from_args(&command);
        let mut command_line = wide_null(&command_line);
        let created = unsafe {
            CreateProcessW(
                application_name_ptr,
                command_line.as_mut_ptr(),
                null(),
                null(),
                1,
                0,
                null(),
                null(),
                &startup,
                &mut process_info,
            )
        };
        let create_process_error = if created == 0 { os_error() } else { 0 };
        if created == 0 {
            set_bootstrap_error("CreateProcessW(pipe)", create_process_error);
            close_handle(input_read);
            close_handle(input_write);
            close_handle(output_read);
            close_handle(output_write);
            return None;
        }

        close_handle(process_info.h_thread);
        close_handle(input_read);
        close_handle(output_write);

        let output = Arc::new(Mutex::new(String::new()));
        let terminal = Arc::new(Mutex::new(TerminalState::new(rows, cols)));
        spawn_conpty_reader(output_read, Arc::clone(&output), Arc::clone(&terminal));

        Some(PipeSession {
            process_handle: process_info.h_process,
            input_read: null_mut(),
            input_write,
            output_write: null_mut(),
            output,
            terminal,
        })
    }

    fn create_session(command: Option<Vec<String>>) -> Option<SessionState> {
        let rows = 24;
        let cols = 80;
        let candidates = match command {
            Some(command) => vec![command],
            None => local_shell_candidates(),
        };
        for retry_delay_ms in [0_u64, 150, 300, 500, 750] {
            if retry_delay_ms > 0 {
                thread::sleep(Duration::from_millis(retry_delay_ms));
            }
            for candidate in &candidates {
                if let Some(backend) = create_conpty_session(Some(candidate.as_slice()), rows, cols) {
                    if conpty_failed_immediately(&backend) {
                        close_conpty_session(backend);
                        if let Some(pipe) = create_pipe_session(candidate.as_slice(), rows, cols) {
                            clear_bootstrap_error();
                            return Some(SessionState {
                                rows,
                                cols,
                                backend: Backend::Pipe(pipe),
                            });
                        }
                        continue;
                    }
                    // A candidate that failed earlier in this loop may have recorded an
                    // error; clear it so a successful session reports no failure detail.
                    clear_bootstrap_error();
                    return Some(SessionState {
                        rows,
                        cols,
                        backend: Backend::Conpty(backend),
                    });
                }
            }
        }
        None
    }

    pub extern "C" fn gort_session_new() -> *mut GortSessionHandle {
        let Some(state) = create_session(None) else {
            return null_mut();
        };

        Box::into_raw(Box::new(GortSessionHandle {
            opaque: Box::into_raw(Box::new(state)) as *mut c_void,
        }))
    }

    pub extern "C" fn gort_session_new_with_command(data: *const u8, len: usize) -> *mut GortSessionHandle {
        let Some(command) = parse_command_args(data, len) else {
            return null_mut();
        };
        let Some(state) = create_session(Some(command)) else {
            return null_mut();
        };

        Box::into_raw(Box::new(GortSessionHandle {
            opaque: Box::into_raw(Box::new(state)) as *mut c_void,
        }))
    }
    pub extern "C" fn gort_session_resize(handle: *mut GortSessionHandle, rows: u16, cols: u16) -> i32 {
        let Some(state) = session_state_mut(handle) else {
            return -1;
        };
        if rows == 0 || cols == 0 {
            return -2;
        }

        let size = Coord {
            x: cols as i16,
            y: rows as i16,
        };
        if let Backend::Conpty(backend) = &state.backend {
            if unsafe { ResizePseudoConsole(backend.pseudo_console, size) } != S_OK {
                return -3;
            }
        }

        state.rows = rows;
        state.cols = cols;
        let terminal = match &state.backend {
            Backend::Conpty(backend) => &backend.terminal,
            Backend::Pipe(backend) => &backend.terminal,
        };
        if let Ok(mut terminal) = terminal.lock() {
            terminal.resize(rows, cols);
        }

        0
    }

    pub extern "C" fn gort_session_write_input(handle: *mut GortSessionHandle, data: *const u8, len: usize) -> i32 {
        let Some(state) = session_state_mut(handle) else {
            return -1;
        };
        if data.is_null() || len == 0 {
            return -2;
        }

        let mut written = 0_u32;
        let ok = unsafe {
            WriteFile(
                match &state.backend {
                    Backend::Conpty(backend) => backend.input_write,
                    Backend::Pipe(backend) => backend.input_write,
                },
                data as *const c_void,
                len as u32,
                &mut written,
                null_mut(),
            )
        };
        if ok == 0 || written != len as u32 {
            -3
        } else {
            0
        }
    }

    #[allow(clippy::too_many_arguments)]
    pub extern "C" fn gort_session_snapshot(
        handle: *mut GortSessionHandle,
        meta: *mut GortSnapshotMeta,
        out_chars: *mut u32,
        out_fg: *mut u32,
        out_bg: *mut u32,
        out_attrs: *mut u16,
        out_widths: *mut u8,
        cell_cap: usize,
    ) -> i32 {
        let Some(state) = session_state_mut(handle) else {
            return -1;
        };
        if meta.is_null() {
            return -2;
        }

        let (running, exit_code) = match &state.backend {
            Backend::Conpty(backend) => conpty_status(backend),
            Backend::Pipe(backend) => pipe_status(backend),
        };
        let output = match &state.backend {
            Backend::Conpty(backend) => &backend.output,
            Backend::Pipe(backend) => &backend.output,
        };
        let terminal = match &state.backend {
            Backend::Conpty(backend) => &backend.terminal,
            Backend::Pipe(backend) => &backend.terminal,
        };
        let output_text = match output.lock() {
            Ok(output) => output.clone(),
            Err(_) => String::new(),
        };
        let preview_text = tail_at_boundary(&output_text, PREVIEW_LIMIT).as_bytes().to_vec();
        let (cursor_row, cursor_col, cursor_visible, grid) = match terminal.lock() {
            Ok(terminal) => (
                terminal.cursor.row as u16,
                terminal.cursor.col as u16,
                terminal.cursor_visible,
                terminal.snapshot_cells(),
            ),
            Err(_) => (0, 0, true, GridSnapshot::empty(state.rows, state.cols)),
        };

        let needed = grid.chars.len();
        let buffers_present = !out_chars.is_null()
            && !out_fg.is_null()
            && !out_bg.is_null()
            && !out_attrs.is_null()
            && !out_widths.is_null();
        let fits = buffers_present && needed <= cell_cap;

        unsafe {
            (*meta).rows = state.rows;
            (*meta).cols = state.cols;
            (*meta).cursor_row = cursor_row;
            (*meta).cursor_col = cursor_col;
            (*meta).cursor_visible = if cursor_visible { 1 } else { 0 };
            (*meta).running = if running { 1 } else { 0 };
            (*meta).exit_code = exit_code;
            (*meta).preview_len = preview_text.len() as u32;
            (*meta).preview.fill(0);
            (&mut (*meta).preview)[..preview_text.len()].copy_from_slice(&preview_text);
            (*meta).cell_rows = grid.rows;
            (*meta).cell_cols = grid.cols;
            (*meta).cells_needed = needed as u32;
            (*meta).cells_len = if fits { needed as u32 } else { 0 };

            // Short buffers are not an error: the caller reads `cells_needed`,
            // grows, and calls again.
            if fits && needed > 0 {
                std::ptr::copy_nonoverlapping(grid.chars.as_ptr(), out_chars, needed);
                std::ptr::copy_nonoverlapping(grid.fg.as_ptr(), out_fg, needed);
                std::ptr::copy_nonoverlapping(grid.bg.as_ptr(), out_bg, needed);
                std::ptr::copy_nonoverlapping(grid.attrs.as_ptr(), out_attrs, needed);
                std::ptr::copy_nonoverlapping(grid.widths.as_ptr(), out_widths, needed);
            }
        }

        0
    }

    pub extern "C" fn gort_session_drain_scrollback(
        handle: *mut GortSessionHandle,
        meta: *mut GortDrainMeta,
        out_chars: *mut u32,
        out_line_lengths: *mut u32,
        chars_cap: usize,
        lines_cap: usize,
    ) -> i32 {
        let Some(state) = session_state_mut(handle) else {
            return -1;
        };
        if meta.is_null() || out_chars.is_null() || out_line_lengths.is_null() {
            return -2;
        }

        let terminal = match &state.backend {
            Backend::Conpty(backend) => &backend.terminal,
            Backend::Pipe(backend) => &backend.terminal,
        };
        let Ok(mut terminal) = terminal.lock() else {
            return -3;
        };

        let (lines, dropped, chars_needed) = terminal.drain_history(chars_cap, lines_cap);
        let pending = terminal.history.len() as u32;
        drop(terminal);

        let mut flat: Vec<u32> = Vec::new();
        let mut lengths: Vec<u32> = Vec::with_capacity(lines.len());
        for line in &lines {
            lengths.push(line.len() as u32);
            flat.extend_from_slice(line);
        }

        unsafe {
            (*meta).lines_written = lines.len() as u32;
            (*meta).chars_written = flat.len() as u32;
            (*meta).chars_needed = chars_needed as u32;
            (*meta).lines_pending = pending;
            (*meta).dropped = dropped;

            if !flat.is_empty() {
                std::ptr::copy_nonoverlapping(flat.as_ptr(), out_chars, flat.len());
            }
            if !lengths.is_empty() {
                std::ptr::copy_nonoverlapping(lengths.as_ptr(), out_line_lengths, lengths.len());
            }
        }

        0
    }

    pub extern "C" fn gort_session_free(handle: *mut GortSessionHandle) {
        if handle.is_null() {
            return;
        }

        unsafe {
            let boxed_handle = Box::from_raw(handle);
            if boxed_handle.opaque.is_null() {
                return;
            }
            let state = Box::from_raw(boxed_handle.opaque as *mut SessionState);
            match state.backend {
                Backend::Conpty(backend) => close_conpty_session(backend),
                Backend::Pipe(backend) => close_pipe_session(backend),
            }
        }
    }
}

#[cfg(not(windows))]
mod platform {
    use super::{GortSessionHandle, GortSnapshot};
    use std::ptr::null_mut;

    pub extern "C" fn gort_session_new() -> *mut GortSessionHandle {
        null_mut()
    }

    pub extern "C" fn gort_session_new_with_command(_data: *const u8, _len: usize) -> *mut GortSessionHandle {
        null_mut()
    }

    pub extern "C" fn gort_session_resize(_handle: *mut GortSessionHandle, _rows: u16, _cols: u16) -> i32 {
        -1
    }

    pub extern "C" fn gort_session_write_input(_handle: *mut GortSessionHandle, _data: *const u8, _len: usize) -> i32 {
        -1
    }

    #[allow(clippy::too_many_arguments)]
    pub extern "C" fn gort_session_snapshot(
        _handle: *mut GortSessionHandle,
        _meta: *mut GortSnapshotMeta,
        _out_chars: *mut u32,
        _out_fg: *mut u32,
        _out_bg: *mut u32,
        _out_attrs: *mut u16,
        _out_widths: *mut u8,
        _cell_cap: usize,
    ) -> i32 {
        -1
    }

    pub extern "C" fn gort_session_drain_scrollback(
        _handle: *mut GortSessionHandle,
        _meta: *mut GortDrainMeta,
        _out_chars: *mut u32,
        _out_line_lengths: *mut u32,
        _chars_cap: usize,
        _lines_cap: usize,
    ) -> i32 {
        -1
    }

    pub extern "C" fn gort_session_free(_handle: *mut GortSessionHandle) {}
}

#[no_mangle]
pub extern "C" fn gort_core_version() -> u32 {
    // 4: snapshot carries full Unicode codepoints and cell widths through
    //    caller-provided buffers instead of a fixed 4096-byte cell array.
    // 5: adds gort_session_drain_scrollback; the core retains scrolled-off
    //    rows and supports the alternate screen.
    5
}

/// Copies the last session-bootstrap failure message (UTF-8, not NUL-terminated)
/// into `buf` up to `cap` bytes and returns the full message length in bytes.
/// A return value greater than `cap` means the message was truncated. Returns 0
/// when no failure has been recorded since the last successful session creation.
#[no_mangle]
pub extern "C" fn gort_last_error_message(buf: *mut u8, cap: usize) -> usize {
    let message = bootstrap_error_message();
    let bytes = message.as_bytes();
    if !buf.is_null() && cap > 0 {
        let copy_len = bytes.len().min(cap);
        unsafe {
            std::ptr::copy_nonoverlapping(bytes.as_ptr(), buf, copy_len);
        }
    }
    bytes.len()
}

#[no_mangle]
pub extern "C" fn gort_session_new() -> *mut GortSessionHandle {
    platform::gort_session_new()
}

#[no_mangle]
pub extern "C" fn gort_session_new_with_command(data: *const u8, len: usize) -> *mut GortSessionHandle {
    platform::gort_session_new_with_command(data, len)
}

#[no_mangle]
pub extern "C" fn gort_session_resize(handle: *mut GortSessionHandle, rows: u16, cols: u16) -> i32 {
    platform::gort_session_resize(handle, rows, cols)
}

#[no_mangle]
pub extern "C" fn gort_session_write_input(handle: *mut GortSessionHandle, data: *const u8, len: usize) -> i32 {
    platform::gort_session_write_input(handle, data, len)
}

#[no_mangle]
#[allow(clippy::too_many_arguments)]
pub extern "C" fn gort_session_snapshot(
    handle: *mut GortSessionHandle,
    meta: *mut GortSnapshotMeta,
    out_chars: *mut u32,
    out_fg: *mut u32,
    out_bg: *mut u32,
    out_attrs: *mut u16,
    out_widths: *mut u8,
    cell_cap: usize,
) -> i32 {
    platform::gort_session_snapshot(
        handle, meta, out_chars, out_fg, out_bg, out_attrs, out_widths, cell_cap,
    )
}

#[no_mangle]
pub extern "C" fn gort_session_drain_scrollback(
    handle: *mut GortSessionHandle,
    meta: *mut GortDrainMeta,
    out_chars: *mut u32,
    out_line_lengths: *mut u32,
    chars_cap: usize,
    lines_cap: usize,
) -> i32 {
    platform::gort_session_drain_scrollback(handle, meta, out_chars, out_line_lengths, chars_cap, lines_cap)
}

#[no_mangle]
pub extern "C" fn gort_session_free(handle: *mut GortSessionHandle) {
    platform::gort_session_free(handle)
}
#[cfg(test)]
mod tests {
    use super::{Style, TerminalState, VtParser, ATTR_BOLD};

    #[test]
    fn parses_cursor_motion_and_clear_sequences() {
        let mut term = TerminalState::new(4, 8);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"abc\x1b[2;3HZX\x1b[K");

        assert_eq!(term.grid[0][0].ch, 'a');
        assert_eq!(term.grid[0][1].ch, 'b');
        assert_eq!(term.grid[0][2].ch, 'c');
        assert_eq!(term.grid[1][2].ch, 'Z');
        assert_eq!(term.grid[1][3].ch, 'X');
        assert_eq!(term.grid[1][4].ch, ' ');
    }

    #[test]
    fn scrolls_and_tracks_cursor_visibility() {
        let mut term = TerminalState::new(2, 4);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"1111\r\n2222\r\n\x1b[?25l");

        assert_eq!(term.grid[0].iter().map(|cell| cell.ch).collect::<String>(), "2222");
        assert_eq!(term.cursor.row, 1);
        assert!(!term.cursor_visible);
    }

    #[test]
    fn parses_sgr_styles_into_cells() {
        let mut term = TerminalState::new(2, 4);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"\x1b[1;31;44mA\x1b[38;2;1;2;3mB\x1b[0mC");

        assert_eq!(term.grid[0][0].ch, 'A');
        assert_eq!(term.grid[0][0].style.fg, 0xaa0000);
        assert_eq!(term.grid[0][0].style.bg, 0x0000aa);
        assert_ne!(term.grid[0][0].style.attrs & ATTR_BOLD, 0);
        assert_eq!(term.grid[0][1].style.fg, 0x010203);
        assert_eq!(term.grid[0][2].style, Style::default());
    }

    #[test]
    fn bootstrap_error_round_trips_through_ffi() {
        // No error recorded yet -> empty message.
        super::clear_bootstrap_error();
        let mut buf = [0_u8; 64];
        assert_eq!(super::gort_last_error_message(buf.as_mut_ptr(), buf.len()), 0);

        // A recorded failure surfaces the stage and the OS error code.
        super::set_bootstrap_error("CreateProcessW", 2);
        let full = super::gort_last_error_message(buf.as_mut_ptr(), buf.len());
        let msg = std::str::from_utf8(&buf[..full.min(buf.len())]).unwrap();
        assert!(msg.contains("CreateProcessW"), "msg = {msg}");
        assert!(msg.contains('2'), "msg = {msg}");

        // A buffer smaller than the message still reports the full length.
        let mut small = [0_u8; 4];
        assert_eq!(super::gort_last_error_message(small.as_mut_ptr(), small.len()), full);
        assert!(full > 4);

        // Clearing resets the message to empty.
        super::clear_bootstrap_error();
        assert_eq!(super::gort_last_error_message(buf.as_mut_ptr(), buf.len()), 0);
    }

    #[test]
    fn non_ascii_survives_the_snapshot_intact() {
        let mut term = TerminalState::new(2, 12);
        let mut parser = VtParser::new();
        // Box-drawing, accented Latin, and a currency sign: all previously
        // collapsed to '?' by the byte-wide transport.
        parser.feed(&mut term, "└─é£".as_bytes());

        let grid = term.snapshot_cells();
        assert_eq!(char::from_u32(grid.chars[0]), Some('└'));
        assert_eq!(char::from_u32(grid.chars[1]), Some('─'));
        assert_eq!(char::from_u32(grid.chars[2]), Some('é'));
        assert_eq!(char::from_u32(grid.chars[3]), Some('£'));
    }

    #[test]
    fn wide_character_occupies_two_columns() {
        let mut term = TerminalState::new(2, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, "漢a".as_bytes());

        assert_eq!(term.grid[0][0].ch, '漢');
        assert_eq!(term.grid[0][0].width, super::WIDTH_WIDE);
        assert_eq!(term.grid[0][1].width, super::WIDTH_CONT);
        // The narrow character lands after the wide pair, not inside it.
        assert_eq!(term.grid[0][2].ch, 'a');
        assert_eq!(term.grid[0][2].width, super::WIDTH_NARROW);
    }

    #[test]
    fn wide_character_wraps_whole_instead_of_splitting() {
        // Five columns: four narrow characters leave exactly one free column,
        // which cannot hold a double-width glyph.
        let mut term = TerminalState::new(3, 5);
        let mut parser = VtParser::new();
        parser.feed(&mut term, "abcd漢".as_bytes());

        // Column 4 stays blank rather than holding half a character.
        assert_eq!(term.grid[0][4].ch, ' ');
        assert_eq!(term.grid[1][0].ch, '漢');
        assert_eq!(term.grid[1][0].width, super::WIDTH_WIDE);
        assert_eq!(term.grid[1][1].width, super::WIDTH_CONT);
    }

    #[test]
    fn overwriting_half_a_wide_pair_clears_its_orphan() {
        let mut term = TerminalState::new(2, 6);
        let mut parser = VtParser::new();
        parser.feed(&mut term, "漢".as_bytes());
        // Return to column 0 and overwrite the leading half with a narrow char.
        parser.feed(&mut term, b"\ry");

        assert_eq!(term.grid[0][0].ch, 'y');
        assert_eq!(term.grid[0][0].width, super::WIDTH_NARROW);
        // The orphaned continuation cell is blanked, not left dangling.
        assert_eq!(term.grid[0][1].width, super::WIDTH_NARROW);
        assert_eq!(term.grid[0][1].ch, ' ');
    }

    #[test]
    fn multibyte_character_split_across_feeds_decodes_intact() {
        let mut term = TerminalState::new(2, 8);
        let mut parser = VtParser::new();
        let bytes = "漢".as_bytes();
        assert_eq!(bytes.len(), 3);

        // Split mid-sequence, exactly as a 1024-byte read boundary would.
        parser.feed(&mut term, &bytes[..1]);
        parser.feed(&mut term, &bytes[1..]);

        assert_eq!(term.grid[0][0].ch, '漢');
    }

    #[test]
    fn invalid_bytes_become_replacement_without_desyncing() {
        let mut term = TerminalState::new(2, 8);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"a\xffb");

        assert_eq!(term.grid[0][0].ch, 'a');
        assert_eq!(term.grid[0][1].ch, '\u{FFFD}');
        // Decoding resumes after the bad byte rather than dropping the rest.
        assert_eq!(term.grid[0][2].ch, 'b');
    }

    #[test]
    fn grid_larger_than_the_old_cell_cap_is_not_truncated() {
        // 120x40 = 4800 cells, past the removed 4096 ceiling.
        let mut term = TerminalState::new(40, 120);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"\x1b[40;120Hz");

        let grid = term.snapshot_cells();
        assert_eq!(grid.chars.len(), 4800);
        assert_eq!(grid.widths.len(), 4800);
        // The character on the final row survives the round trip.
        assert_eq!(char::from_u32(grid.chars[4799]), Some('z'));
    }

    #[test]
    fn scrolled_off_rows_are_retained_in_history() {
        let mut term = TerminalState::new(2, 10);
        let mut parser = VtParser::new();
        // Four lines through a two-row screen: the first two scroll off.
        parser.feed(&mut term, b"one\r\ntwo\r\nthree\r\nfour");

        let (lines, dropped, needed) = term.drain_history(4096, 64);
        assert_eq!(dropped, 0);
        assert_eq!(needed, 0);
        let text: Vec<String> = lines
            .iter()
            .map(|line| line.iter().filter_map(|c| char::from_u32(*c)).collect())
            .collect();
        assert_eq!(text, vec!["one".to_string(), "two".to_string()]);
    }

    #[test]
    fn draining_history_empties_the_queue() {
        let mut term = TerminalState::new(2, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"a\r\nb\r\nc\r\nd");

        let (first, _, _) = term.drain_history(4096, 64);
        assert_eq!(first.len(), 2);
        // A second drain with nothing new returns nothing.
        let (second, _, _) = term.drain_history(4096, 64);
        assert!(second.is_empty());
    }

    #[test]
    fn drain_respects_line_capacity_and_reports_pending() {
        let mut term = TerminalState::new(2, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"a\r\nb\r\nc\r\nd\r\ne");

        // Three rows scrolled off; ask for one at a time.
        let (batch, _, _) = term.drain_history(4096, 1);
        assert_eq!(batch.len(), 1);
        assert_eq!(term.history.len(), 2);
    }

    #[test]
    fn drain_reports_requirement_when_a_single_line_cannot_fit() {
        let mut term = TerminalState::new(2, 40);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"0123456789012345678901234567890123456789\r\nx\r\ny");

        // A capacity far below the first queued line's length.
        let (lines, _, needed) = term.drain_history(4, 64);
        assert!(lines.is_empty());
        assert!(needed > 4, "expected a required size above the cap, got {needed}");
        // Nothing was consumed, so a retry with room still yields the line.
        let (retry, _, needed_again) = term.drain_history(4096, 64);
        assert_eq!(needed_again, 0);
        assert!(!retry.is_empty());
    }

    #[test]
    fn history_overflow_is_bounded_and_reported() {
        let mut term = TerminalState::new(2, 4);
        for _ in 0..(super::HISTORY_LIMIT + 25) {
            term.scroll_up(1);
        }

        assert_eq!(term.history.len(), super::HISTORY_LIMIT);
        let (_, dropped, _) = term.drain_history(usize::MAX, usize::MAX);
        assert_eq!(dropped, 25);
    }

    #[test]
    fn alternate_screen_does_not_pollute_history() {
        let mut term = TerminalState::new(2, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"real1\r\nreal2\r\nreal3");
        let (before, _, _) = term.drain_history(4096, 64);
        assert_eq!(before.len(), 1);

        // Enter the alternate screen and scroll heavily, as a TUI would.
        parser.feed(&mut term, b"\x1b[?1049h");
        parser.feed(&mut term, b"tui1\r\ntui2\r\ntui3\r\ntui4\r\ntui5");
        let (during, _, _) = term.drain_history(4096, 64);
        assert!(during.is_empty(), "alternate screen output leaked into history: {during:?}");
    }

    #[test]
    fn leaving_alternate_screen_restores_the_primary_grid() {
        let mut term = TerminalState::new(3, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"shell");
        assert_eq!(term.grid[0][0].ch, 's');

        parser.feed(&mut term, b"\x1b[?1049h");
        parser.feed(&mut term, b"TUI");
        assert_eq!(term.grid[0][0].ch, 'T');

        parser.feed(&mut term, b"\x1b[?1049l");
        // The shell view is back, not the TUI's drawing.
        assert_eq!(term.grid[0][0].ch, 's');
        assert_eq!(term.grid[0][1].ch, 'h');
    }

    #[test]
    fn legacy_alternate_screen_codes_are_handled() {
        let mut term = TerminalState::new(3, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"base");

        parser.feed(&mut term, b"\x1b[?47h");
        assert!(term.alt_grid.is_some());
        parser.feed(&mut term, b"\x1b[?47l");
        assert!(term.alt_grid.is_none());
        assert_eq!(term.grid[0][0].ch, 'b');
    }

    #[test]
    fn drained_lines_skip_wide_continuation_cells() {
        let mut term = TerminalState::new(2, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, "漢字\r\nx\r\ny".as_bytes());

        let (lines, _, _) = term.drain_history(4096, 64);
        let first: String = lines[0].iter().filter_map(|c| char::from_u32(*c)).collect();
        // Two glyphs, not two glyphs plus two blank continuation columns.
        assert_eq!(first, "漢字");
    }

    #[test]
    fn shrinking_resize_captures_the_rows_it_drops() {
        let mut term = TerminalState::new(4, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"r1\r\nr2\r\nr3\r\nr4");
        // Nothing has scrolled yet on a 4-row screen.
        let (before, _, _) = term.drain_history(4096, 64);
        assert!(before.is_empty());

        term.resize(2, 10);
        let (after, _, _) = term.drain_history(4096, 64);
        let text: Vec<String> = after
            .iter()
            .map(|line| line.iter().filter_map(|c| char::from_u32(*c)).collect())
            .collect();
        assert_eq!(text, vec!["r1".to_string(), "r2".to_string()]);
    }

    #[test]
    fn in_screen_line_edits_do_not_enter_history() {
        let mut term = TerminalState::new(4, 10);
        let mut parser = VtParser::new();
        parser.feed(&mut term, b"a\r\nb\r\nc\r\nd");
        let _ = term.drain_history(4096, 64);

        // Delete-line and insert-line are edits within the screen, not scroll.
        parser.feed(&mut term, b"\x1b[H\x1b[M\x1b[L");
        let (lines, _, _) = term.drain_history(4096, 64);
        assert!(lines.is_empty(), "line edits leaked into history: {lines:?}");
    }

    #[test]
    fn combining_marks_do_not_consume_a_column() {
        let mut term = TerminalState::new(2, 8);
        let mut parser = VtParser::new();
        // 'e' followed by a combining acute accent.
        parser.feed(&mut term, "e\u{0301}x".as_bytes());

        assert_eq!(term.grid[0][0].ch, 'e');
        // The mark is dropped rather than shifting the row right.
        assert_eq!(term.grid[0][1].ch, 'x');
    }
}















