//go:build !windows || !cgo

package termcore

import "fmt"

type Runtime struct{}

type Session struct{}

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
	return nil, fmt.Errorf("termcore cgo bridge is unavailable on this platform or build")
}

func (r *Runtime) Available() bool {
	return false
}

func (r *Runtime) Version() uint32 {
	return 0
}

func (r *Runtime) NewSession() (*Session, error) {
	return nil, fmt.Errorf("termcore unavailable")
}

func (r *Runtime) NewCommandSession(args []string) (*Session, error) {
	return nil, fmt.Errorf("termcore unavailable")
}

func (r *Runtime) Close() error {
	return nil
}

func (s *Session) Resize(rows, cols uint16) error {
	return fmt.Errorf("termcore unavailable")
}

func (s *Session) WriteInput(input string) error {
	return fmt.Errorf("termcore unavailable")
}

func (s *Session) Snapshot() (Snapshot, error) {
	return Snapshot{}, fmt.Errorf("termcore unavailable")
}

func (s *Session) DrainScrollback() ([]string, int, error) {
	return nil, 0, fmt.Errorf("termcore unavailable")
}

func (s *Session) Close() error {
	return nil
}
