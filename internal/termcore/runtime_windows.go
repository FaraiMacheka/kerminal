//go:build windows && cgo

package termcore

/*
#cgo windows CFLAGS: -I${SRCDIR}/include
#cgo windows LDFLAGS: -L${SRCDIR}/../../rust-core/target/debug -lgorustterm_core
#include "gorustterm_core.h"
*/
import "C"

import "fmt"

type Runtime struct {
	version uint32
}

type Session struct {
	handle *C.GortSessionHandle
}

type Snapshot struct {
	Rows          uint16
	Cols          uint16
	CursorRow     uint16
	CursorCol     uint16
	CursorVisible bool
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

	handle := C.gort_session_new()
	if handle == nil {
		return nil, fmt.Errorf("rust core returned nil session handle")
	}

	return &Session{handle: handle}, nil
}

func (r *Runtime) Close() error {
	return nil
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

func (s *Session) Snapshot() (Snapshot, error) {
	if s == nil || s.handle == nil {
		return Snapshot{}, fmt.Errorf("session unavailable")
	}

	var snapshot C.GortSnapshot
	result := int32(C.gort_session_snapshot(s.handle, &snapshot))
	if result != 0 {
		return Snapshot{}, fmt.Errorf("rust core snapshot failed: %d", result)
	}

	return Snapshot{
		Rows:          uint16(snapshot.rows),
		Cols:          uint16(snapshot.cols),
		CursorRow:     uint16(snapshot.cursor_row),
		CursorCol:     uint16(snapshot.cursor_col),
		CursorVisible: snapshot.cursor_visible != 0,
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
