//go:build windows && cgo

package termcore

/*
#cgo windows CFLAGS: -I${SRCDIR}/include
#cgo windows LDFLAGS: -L${SRCDIR}/../../rust-core/target/debug -lgorustterm_core
#include "gorustterm_core.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"time"
	"unsafe"
)

type Runtime struct {
	version uint32
}

type Session struct {
	handle *C.GortSessionHandle

	// Cell buffers reused across snapshots so the render loop does not
	// allocate per frame. Grown on demand when the grid outgrows them.
	bufChars  []uint32
	bufFG     []uint32
	bufBG     []uint32
	bufAttrs  []uint16
	bufWidths []uint8

	// Scrollback drain buffers, likewise reused across calls.
	drainChars   []uint32
	drainLengths []uint32
}

// Column counts reported in the core's widths array.
const (
	cWidthContinuation uint8 = 0
	cWidthWide         uint8 = 2
)

type StyledCell struct {
	Char       rune
	FG         uint32
	BG         uint32
	Attributes uint16
	// Continuation marks the trailing column of a double-width character. It
	// carries no glyph, and renderers must skip it or the character prints
	// twice. The zero value is a normal single-width cell, so cells built
	// without this field render correctly.
	Continuation bool
}

type Snapshot struct {
	Rows          uint16
	Cols          uint16
	CursorRow     uint16
	CursorCol     uint16
	CursorVisible bool
	Running       bool
	ExitCode      int32
	Preview       string
	CellRows      uint16
	CellCols      uint16
	GridLines     []string
	Cells         []StyledCell
}

func Load() (*Runtime, error) {
	version := uint32(C.gort_core_version())
	if version == 0 {
		return nil, fmt.Errorf("rust core reported invalid version")
	}

	return &Runtime{version: version}, nil
}

func (r *Runtime) Available() bool {
	return r != nil && r.version != 0
}

func (r *Runtime) Version() uint32 {
	if r == nil {
		return 0
	}
	return r.version
}

func (r *Runtime) NewSession() (*Session, error) {
	if !r.Available() {
		return nil, fmt.Errorf("rust core unavailable")
	}

	for _, delay := range []time.Duration{0, 150 * time.Millisecond, 300 * time.Millisecond, 500 * time.Millisecond, time.Second} {
		if delay > 0 {
			time.Sleep(delay)
		}
		handle := C.gort_session_new()
		if handle != nil {
			return &Session{handle: handle}, nil
		}
	}

	return nil, nilHandleError("session", lastBootstrapError())
}

func (r *Runtime) NewCommandSession(args []string) (*Session, error) {
	if len(args) == 0 {
		return r.NewSession()
	}
	if !r.Available() {
		return nil, fmt.Errorf("rust core unavailable")
	}

	payload := encodeCommandArgs(args)
	if len(payload) == 0 {
		return r.NewSession()
	}
	for _, delay := range []time.Duration{0, 150 * time.Millisecond, 300 * time.Millisecond, 500 * time.Millisecond} {
		if delay > 0 {
			time.Sleep(delay)
		}
		handle := C.gort_session_new_with_command((*C.uint8_t)(unsafe.Pointer(&payload[0])), C.uintptr_t(len(payload)))
		if handle != nil {
			return &Session{handle: handle}, nil
		}
	}

	return nil, nilHandleError("command session", lastBootstrapError())
}

func (r *Runtime) Close() error {
	return nil
}

// lastBootstrapError returns the most recent session-bootstrap failure detail
// recorded by the Rust core, or "" when none was recorded.
func lastBootstrapError() string {
	buf := make([]byte, 256)
	length := int(C.gort_last_error_message((*C.uint8_t)(unsafe.Pointer(&buf[0])), C.uintptr_t(len(buf))))
	if length <= 0 {
		return ""
	}
	if length > len(buf) {
		length = len(buf)
	}
	return string(buf[:length])
}

func (s *Session) Resize(rows, cols uint16) error {
	if s == nil || s.handle == nil {
		return fmt.Errorf("session unavailable")
	}

	result := int32(C.gort_session_resize(s.handle, C.uint16_t(rows), C.uint16_t(cols)))
	if result != 0 {
		return fmt.Errorf("rust core resize failed: %d", result)
	}
	return nil
}

func (s *Session) WriteInput(input string) error {
	if s == nil || s.handle == nil {
		return fmt.Errorf("session unavailable")
	}
	if input == "" {
		return nil
	}

	bytes := []byte(input)
	result := int32(C.gort_session_write_input(s.handle, (*C.uint8_t)(unsafe.Pointer(&bytes[0])), C.uintptr_t(len(bytes))))
	if result != 0 {
		return fmt.Errorf("rust core write input failed: %d", result)
	}
	return nil
}

// ensureCellCapacity grows the reusable cell buffers to hold at least n cells.
func (s *Session) ensureCellCapacity(n int) {
	if len(s.bufChars) >= n {
		return
	}
	s.bufChars = make([]uint32, n)
	s.bufFG = make([]uint32, n)
	s.bufBG = make([]uint32, n)
	s.bufAttrs = make([]uint16, n)
	s.bufWidths = make([]uint8, n)
}

func (s *Session) Snapshot() (Snapshot, error) {
	if s == nil || s.handle == nil {
		return Snapshot{}, fmt.Errorf("session unavailable")
	}

	// Start with a grid-sized guess; the core reports what it actually needs.
	s.ensureCellCapacity(80 * 25)

	var meta C.GortSnapshotMeta
	// One retry is enough: cells_needed is exact, so the second call fits.
	for attempt := 0; attempt < 2; attempt++ {
		result := int32(C.gort_session_snapshot(
			s.handle,
			&meta,
			(*C.uint32_t)(unsafe.Pointer(&s.bufChars[0])),
			(*C.uint32_t)(unsafe.Pointer(&s.bufFG[0])),
			(*C.uint32_t)(unsafe.Pointer(&s.bufBG[0])),
			(*C.uint16_t)(unsafe.Pointer(&s.bufAttrs[0])),
			(*C.uint8_t)(unsafe.Pointer(&s.bufWidths[0])),
			C.uintptr_t(len(s.bufChars)),
		))
		if result != 0 {
			return Snapshot{}, fmt.Errorf("rust core snapshot failed: %d", result)
		}
		if int(meta.cells_needed) <= len(s.bufChars) {
			break
		}
		s.ensureCellCapacity(int(meta.cells_needed))
	}

	preview := ""
	if meta.preview_len > 0 {
		preview = C.GoStringN((*C.char)(unsafe.Pointer(&meta.preview[0])), C.int(meta.preview_len))
	}

	count := int(meta.cells_len)
	gridLines := make([]string, 0, int(meta.cell_rows))
	styledCells := make([]StyledCell, 0, count)
	if count > 0 && meta.cell_cols > 0 {
		for idx := 0; idx < count; idx++ {
			styledCells = append(styledCells, StyledCell{
				Char:         rune(s.bufChars[idx]),
				FG:           s.bufFG[idx],
				BG:           s.bufBG[idx],
				Attributes:   s.bufAttrs[idx],
				Continuation: s.bufWidths[idx] == cWidthContinuation,
			})
		}

		width := int(meta.cell_cols)
		var line strings.Builder
		for start := 0; start+width <= count; start += width {
			line.Reset()
			for col := 0; col < width; col++ {
				cell := styledCells[start+col]
				// Continuation cells are the second column of a wide glyph;
				// emitting them would duplicate the character in text views,
				// scrollback, search, and clipboard selections.
				if cell.Continuation {
					continue
				}
				line.WriteRune(cell.Char)
			}
			gridLines = append(gridLines, strings.TrimRight(line.String(), " "))
		}
	}

	return Snapshot{
		Rows:          uint16(meta.rows),
		Cols:          uint16(meta.cols),
		CursorRow:     uint16(meta.cursor_row),
		CursorCol:     uint16(meta.cursor_col),
		CursorVisible: meta.cursor_visible != 0,
		Running:       meta.running != 0,
		ExitCode:      int32(meta.exit_code),
		Preview:       preview,
		CellRows:      uint16(meta.cell_rows),
		CellCols:      uint16(meta.cell_cols),
		GridLines:     gridLines,
		Cells:         styledCells,
	}, nil
}

// DrainScrollback removes and returns every line that has scrolled off the top
// of the terminal since the previous call, in order. The second return value
// counts lines the core had to discard because the caller fell too far behind;
// it is normally zero.
//
// Lines arrive as finished text: wide-character continuation cells and
// trailing blanks are already removed by the core.
func (s *Session) DrainScrollback() ([]string, int, error) {
	if s == nil || s.handle == nil {
		return nil, 0, fmt.Errorf("session unavailable")
	}

	if len(s.drainChars) == 0 {
		s.drainChars = make([]uint32, 64*1024)
		s.drainLengths = make([]uint32, 4096)
	}

	var lines []string
	dropped := 0
	// Each pass takes whole lines that fit; loop until the core reports
	// nothing left queued.
	for {
		var meta C.GortDrainMeta
		result := int32(C.gort_session_drain_scrollback(
			s.handle,
			&meta,
			(*C.uint32_t)(unsafe.Pointer(&s.drainChars[0])),
			(*C.uint32_t)(unsafe.Pointer(&s.drainLengths[0])),
			C.uintptr_t(len(s.drainChars)),
			C.uintptr_t(len(s.drainLengths)),
		))
		if result != 0 {
			return lines, dropped, fmt.Errorf("rust core scrollback drain failed: %d", result)
		}
		dropped += int(meta.dropped)

		// A line longer than the buffer: grow to fit it and retry.
		if meta.chars_needed > 0 {
			s.drainChars = make([]uint32, int(meta.chars_needed))
			continue
		}

		offset := 0
		for i := 0; i < int(meta.lines_written); i++ {
			length := int(s.drainLengths[i])
			runes := make([]rune, length)
			for j := 0; j < length; j++ {
				runes[j] = rune(s.drainChars[offset+j])
			}
			offset += length
			lines = append(lines, string(runes))
		}

		if meta.lines_pending == 0 {
			return lines, dropped, nil
		}
		// Guard against a pathological case where no progress is made.
		if meta.lines_written == 0 {
			return lines, dropped, nil
		}
	}
}

func (s *Session) Close() error {
	if s == nil || s.handle == nil {
		return nil
	}

	C.gort_session_free(s.handle)
	s.handle = nil
	return nil
}
