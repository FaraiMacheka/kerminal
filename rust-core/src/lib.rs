use std::ffi::c_void;
use std::sync::{Arc, Mutex};

const OUTPUT_LIMIT: usize = 16384;
const PREVIEW_LIMIT: usize = 512;
const CELL_LIMIT: usize = 4096;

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

#[repr(C)]
pub struct GortSnapshot {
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
    cells_len: u32,
    cells: [u8; CELL_LIMIT],
    cell_fg: [u32; CELL_LIMIT],
    cell_bg: [u32; CELL_LIMIT],
    cell_attrs: [u16; CELL_LIMIT],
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

fn append_output(shared: &Arc<Mutex<String>>, chunk: &[u8]) {
    let text = String::from_utf8_lossy(chunk);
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
}

impl Cell {
    fn blank() -> Self {
        Self {
            ch: ' ',
            style: Style::default(),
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
        }
    }

    fn resize(&mut self, rows: u16, cols: u16) {
        let rows = rows.max(1) as usize;
        let cols = cols.max(1) as usize;

        if self.grid.len() > rows {
            let drain = self.grid.len() - rows;
            self.grid.drain(..drain);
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

    fn snapshot_cells(&self) -> (u16, u16, Vec<u8>, Vec<u32>, Vec<u32>, Vec<u16>) {
        let mut flat = Vec::with_capacity(self.rows.saturating_mul(self.cols));
        let mut fg = Vec::with_capacity(self.rows.saturating_mul(self.cols));
        let mut bg = Vec::with_capacity(self.rows.saturating_mul(self.cols));
        let mut attrs = Vec::with_capacity(self.rows.saturating_mul(self.cols));
        for row in &self.grid {
            for cell in row {
                flat.push(if cell.ch.is_ascii() { cell.ch as u8 } else { b'?' });
                fg.push(cell.style.fg);
                bg.push(cell.style.bg);
                attrs.push(cell.style.attrs);
            }
        }
        if flat.len() > CELL_LIMIT {
            flat.truncate(CELL_LIMIT);
            fg.truncate(CELL_LIMIT);
            bg.truncate(CELL_LIMIT);
            attrs.truncate(CELL_LIMIT);
        }
        (self.rows as u16, self.cols as u16, flat, fg, bg, attrs)
    }

    fn put_char(&mut self, ch: char) {
        if self.pending_wrap {
            self.pending_wrap = false;
            self.cursor.col = 0;
            self.linefeed();
        }
        if self.cursor.row >= self.rows || self.cursor.col >= self.cols {
            return;
        }
        self.grid[self.cursor.row][self.cursor.col] = Cell {
            ch,
            style: self.style,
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
                self.grid.remove(0);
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
}
impl VtParser {
    fn new() -> Self {
        Self {
            state: ParseState::Ground,
        }
    }

    fn feed(&mut self, term: &mut TerminalState, bytes: &[u8]) {
        let text = String::from_utf8_lossy(bytes);
        for ch in text.chars() {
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
            }
            (true, 'l') => {
                if params.contains(&25) {
                    term.cursor_visible = false;
                }
            }
            _ => {}
        }
    }
}

#[cfg(windows)]
mod platform {
    use super::{append_output, clear_bootstrap_error, command_line_from_args, parse_command_args, set_bootstrap_error, tail_at_boundary, Arc, GortSessionHandle, GortSnapshot, Mutex, PREVIEW_LIMIT, TerminalState, VtParser, COLOR_DEFAULT};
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
    const CREATE_UNICODE_ENVIRONMENT: Dword = 0x0000_0400;
    const PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE: usize = 0x0002_0016;
    const WAIT_TIMEOUT: Dword = 258;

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
        input_write: Handle,
        output: Arc<Mutex<String>>,
        terminal: Arc<Mutex<TerminalState>>,
    }

    struct SessionState {
        rows: u16,
        cols: u16,
        backend: ConptySession,
    }

    #[link(name = "kernel32")]
    extern "system" {
        fn CreatePipe(read_pipe: *mut Handle, write_pipe: *mut Handle, pipe_attributes: *const c_void, size: Dword) -> Bool;
        fn ReadFile(handle: Handle, buffer: *mut c_void, bytes_to_read: Dword, bytes_read: *mut Dword, overlapped: *mut c_void) -> Bool;
        fn WriteFile(handle: Handle, buffer: *const c_void, bytes_to_write: Dword, bytes_written: *mut Dword, overlapped: *mut c_void) -> Bool;
        fn CloseHandle(handle: Handle) -> Bool;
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

    fn sanitize_child_path(path: &str) -> String {
        let toolchain = std::path::Path::new("C:\\kerminal\\tools\\llvm-mingw\\bin");
        let filtered = std::env::split_paths(OsStr::new(path))
            .filter(|entry| entry != toolchain)
            .collect::<Vec<_>>();
        std::env::join_paths(filtered)
            .unwrap_or_else(|_| OsStr::new(path).to_os_string())
            .to_string_lossy()
            .into_owned()
    }

    fn build_child_environment() -> Vec<u16> {
        let mut vars = std::env::vars().collect::<Vec<_>>();
        vars.retain(|(key, _)| {
            !matches!(
                key.as_str(),
                "CC" | "CXX" | "CGO_ENABLED" | "GOCACHE" | "AR" | "LD" | "LIBRARY_PATH" | "CPATH" | "C_INCLUDE_PATH" | "CPLUS_INCLUDE_PATH"
            )
        });
        for (key, value) in &mut vars {
            if key.eq_ignore_ascii_case("PATH") {
                *value = sanitize_child_path(value);
            }
        }
        vars.sort_by(|a, b| a.0.cmp(&b.0));

        let mut block = Vec::new();
        for (key, value) in vars {
            block.extend(wide_null(&format!("{}={}", key, value)));
        }
        block.push(0);
        block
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
                append_output(&shared, chunk);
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

    fn create_conpty_session(command: Option<&[String]>, rows: u16, cols: u16) -> Option<ConptySession> {
        let mut input_read = null_mut();
        let mut input_write = null_mut();
        let mut output_read = null_mut();
        let mut output_write = null_mut();

        if unsafe { CreatePipe(&mut input_read, &mut input_write, null(), 0) } == 0 {
            set_bootstrap_error("CreatePipe(stdin)", os_error());
            return None;
        }
        if unsafe { CreatePipe(&mut output_read, &mut output_write, null(), 0) } == 0 {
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

        close_handle(input_read);
        close_handle(output_write);

        let mut attr_list_size = 0_usize;
        unsafe {
            let _ = InitializeProcThreadAttributeList(null_mut(), 1, 0, &mut attr_list_size);
        }
        let mut attr_buffer = vec![0_u8; attr_list_size];
        let attr_list = attr_buffer.as_mut_ptr() as *mut c_void;
        if unsafe { InitializeProcThreadAttributeList(attr_list, 1, 0, &mut attr_list_size) } == 0 {
            set_bootstrap_error("InitializeProcThreadAttributeList", os_error());
            unsafe { ClosePseudoConsole(pseudo_console) };
            close_handle(input_write);
            close_handle(output_read);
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
            close_handle(input_write);
            close_handle(output_read);
            return None;
        }

        let mut startup: StartupInfoExW = unsafe { zeroed() };
        startup.startup_info.cb = size_of::<StartupInfoExW>() as u32;
        startup.lp_attribute_list = attr_list;

        let mut process_info: ProcessInformation = unsafe { zeroed() };
        let system_root = std::env::var("SystemRoot").unwrap_or_else(|_| "C:\\Windows".to_string());
        let default_shell = format!("{}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe", system_root);
        let default_cmd = std::env::var("COMSPEC")
            .unwrap_or_else(|_| "C:\\Windows\\System32\\cmd.exe".to_string());
        let mut launch_args = match command {
            Some(args) => args.to_vec(),
            None => vec![default_shell.clone(), "-NoLogo".to_string()],
        };
        if let Some(program) = launch_args.first_mut() {
            if program.eq_ignore_ascii_case("cmd") || program.eq_ignore_ascii_case("cmd.exe") {
                *program = default_cmd.clone();
            } else if program.eq_ignore_ascii_case("powershell") || program.eq_ignore_ascii_case("powershell.exe") {
                *program = default_shell.clone();
            }
        }
        let application_name = wide_null(&launch_args[0]);
        let command_line = command_line_from_args(&launch_args);
        let mut command_line = wide_null(&command_line);
        let mut environment = build_child_environment();
        let created = unsafe {
            CreateProcessW(
                application_name.as_ptr(),
                command_line.as_mut_ptr(),
                null(),
                null(),
                0,
                EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT,
                environment.as_mut_ptr().cast::<c_void>(),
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
            close_handle(input_write);
            close_handle(output_read);
            return None;
        }

        close_handle(process_info.h_thread);

        let output = Arc::new(Mutex::new(String::new()));
        let terminal = Arc::new(Mutex::new(TerminalState::new(rows, cols)));
        spawn_conpty_reader(output_read, Arc::clone(&output), Arc::clone(&terminal));

        let session = ConptySession {
            pseudo_console,
            process_handle: process_info.h_process,
            input_write,
            output,
            terminal,
        };

        Some(session)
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
                    // A candidate that failed earlier in this loop may have recorded an
                    // error; clear it so a successful session reports no failure detail.
                    clear_bootstrap_error();
                    return Some(SessionState { rows, cols, backend });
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
        if unsafe { ResizePseudoConsole(state.backend.pseudo_console, size) } != S_OK {
            return -3;
        }

        state.rows = rows;
        state.cols = cols;
        if let Ok(mut terminal) = state.backend.terminal.lock() {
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
                state.backend.input_write,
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

    pub extern "C" fn gort_session_snapshot(handle: *mut GortSessionHandle, snapshot: *mut GortSnapshot) -> i32 {
        let Some(state) = session_state_mut(handle) else {
            return -1;
        };
        if snapshot.is_null() {
            return -2;
        }

        let (running, exit_code) = conpty_status(&state.backend);
        let output_text = match state.backend.output.lock() {
            Ok(output) => output.clone(),
            Err(_) => String::new(),
        };
        let preview_text = tail_at_boundary(&output_text, PREVIEW_LIMIT).as_bytes().to_vec();
        let (cursor_row, cursor_col, cursor_visible, cell_rows, cell_cols, cell_bytes, cell_fg, cell_bg, cell_attrs) =
            match state.backend.terminal.lock() {
                Ok(terminal) => {
                    let (rows, cols, cells, fg, bg, attrs) = terminal.snapshot_cells();
                    (
                        terminal.cursor.row as u16,
                        terminal.cursor.col as u16,
                        terminal.cursor_visible,
                        rows,
                        cols,
                        cells,
                        fg,
                        bg,
                        attrs,
                    )
                }
                Err(_) => (0, 0, true, state.rows, state.cols, Vec::new(), Vec::new(), Vec::new(), Vec::new()),
            };

        unsafe {
            (*snapshot).rows = state.rows;
            (*snapshot).cols = state.cols;
            (*snapshot).cursor_row = cursor_row;
            (*snapshot).cursor_col = cursor_col;
            (*snapshot).cursor_visible = if cursor_visible { 1 } else { 0 };
            (*snapshot).running = if running { 1 } else { 0 };
            (*snapshot).exit_code = exit_code;
            (*snapshot).preview_len = preview_text.len() as u32;
            (*snapshot).preview.fill(0);
            (&mut (*snapshot).preview)[..preview_text.len()].copy_from_slice(&preview_text);
            (*snapshot).cell_rows = cell_rows;
            (*snapshot).cell_cols = cell_cols;
            (*snapshot).cells_len = cell_bytes.len() as u32;
            (*snapshot).cells.fill(0);
            (*snapshot).cell_fg.fill(COLOR_DEFAULT);
            (*snapshot).cell_bg.fill(COLOR_DEFAULT);
            (*snapshot).cell_attrs.fill(0);
            (&mut (*snapshot).cells)[..cell_bytes.len()].copy_from_slice(&cell_bytes);
            (&mut (*snapshot).cell_fg)[..cell_fg.len()].copy_from_slice(&cell_fg);
            (&mut (*snapshot).cell_bg)[..cell_bg.len()].copy_from_slice(&cell_bg);
            (&mut (*snapshot).cell_attrs)[..cell_attrs.len()].copy_from_slice(&cell_attrs);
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
            let exit_cmd = b"exit\r\n";
            let mut written = 0_u32;
            let _ = WriteFile(
                state.backend.input_write,
                exit_cmd.as_ptr() as *const c_void,
                exit_cmd.len() as u32,
                &mut written,
                null_mut(),
            );
            let wait = WaitForSingleObject(state.backend.process_handle, 1000);
            if wait == WAIT_TIMEOUT {
                let _ = TerminateProcess(state.backend.process_handle, 1);
                let _ = WaitForSingleObject(state.backend.process_handle, 1000);
            }
            close_handle(state.backend.input_write);
            close_handle(state.backend.process_handle);
            ClosePseudoConsole(state.backend.pseudo_console);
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

    pub extern "C" fn gort_session_snapshot(_handle: *mut GortSessionHandle, _snapshot: *mut GortSnapshot) -> i32 {
        -1
    }

    pub extern "C" fn gort_session_free(_handle: *mut GortSessionHandle) {}
}

#[no_mangle]
pub extern "C" fn gort_core_version() -> u32 {
    3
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
pub extern "C" fn gort_session_snapshot(handle: *mut GortSessionHandle, snapshot: *mut GortSnapshot) -> i32 {
    platform::gort_session_snapshot(handle, snapshot)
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
}















