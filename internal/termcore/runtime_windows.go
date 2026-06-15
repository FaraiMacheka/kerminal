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
}

type StyledCell struct {
	Char       rune
	FG         uint32
	BG         uint32
	Attributes uint16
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

func (s *Session) Snapshot() (Snapshot, error) {
	if s == nil || s.handle == nil {
		return Snapshot{}, fmt.Errorf("session unavailable")
	}

	var snapshot C.GortSnapshot
	result := int32(C.gort_session_snapshot(s.handle, &snapshot))
	if result != 0 {
		return Snapshot{}, fmt.Errorf("rust core snapshot failed: %d", result)
	}

	preview := ""
	if snapshot.preview_len > 0 {
		preview = C.GoStringN((*C.char)(unsafe.Pointer(&snapshot.preview[0])), C.int(snapshot.preview_len))
	}

	gridLines := make([]string, 0, int(snapshot.cell_rows))
	styledCells := make([]StyledCell, 0, int(snapshot.cells_len))
	if snapshot.cells_len > 0 && snapshot.cell_cols > 0 {
		cells := C.GoBytes(unsafe.Pointer(&snapshot.cells[0]), C.int(snapshot.cells_len))
		fg := unsafe.Slice((*uint32)(unsafe.Pointer(&snapshot.cell_fg[0])), int(snapshot.cells_len))
		bg := unsafe.Slice((*uint32)(unsafe.Pointer(&snapshot.cell_bg[0])), int(snapshot.cells_len))
		attrs := unsafe.Slice((*uint16)(unsafe.Pointer(&snapshot.cell_attrs[0])), int(snapshot.cells_len))
		width := int(snapshot.cell_cols)
		for idx, cell := range cells {
			styledCells = append(styledCells, StyledCell{
				Char:       rune(cell),
				FG:         fg[idx],
				BG:         bg[idx],
				Attributes: attrs[idx],
			})
		}
		for start := 0; start+width <= len(cells); start += width {
			line := strings.TrimRight(string(cells[start:start+width]), " ")
			gridLines = append(gridLines, line)
		}
	}

	return Snapshot{
		Rows:          uint16(snapshot.rows),
		Cols:          uint16(snapshot.cols),
		CursorRow:     uint16(snapshot.cursor_row),
		CursorCol:     uint16(snapshot.cursor_col),
		CursorVisible: snapshot.cursor_visible != 0,
		Running:       snapshot.running != 0,
		ExitCode:      int32(snapshot.exit_code),
		Preview:       preview,
		CellRows:      uint16(snapshot.cell_rows),
		CellCols:      uint16(snapshot.cell_cols),
		GridLines:     gridLines,
		Cells:         styledCells,
	}, nil
}

func (s *Session) Close() error {
	if s == nil || s.handle == nil {
		return nil
	}

	C.gort_session_free(s.handle)
	s.handle = nil
	return nil
}
