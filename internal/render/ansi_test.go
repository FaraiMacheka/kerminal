package render

import (
	"strings"
	"testing"

	"gorustterm/internal/termcore"
)

func TestANSIIncludesStylesAndCursor(t *testing.T) {
	snapshot := termcore.Snapshot{
		CellRows:      1,
		CellCols:      3,
		CursorRow:     0,
		CursorCol:     2,
		CursorVisible: true,
		Cells: []termcore.StyledCell{
			{Char: 'A', FG: 0xff0000, BG: colorDefault, Attributes: attrBold},
			{Char: 'B', FG: 0x00ff00, BG: 0x0000ff, Attributes: attrUnderline},
			{Char: 'C', FG: colorDefault, BG: colorDefault},
		},
	}

	frame, err := ANSI(snapshot)
	if err != nil {
		t.Fatalf("ANSI returned error: %v", err)
	}
	if got := strings.Join(frame.Lines, "|"); got != "ABC" {
		t.Fatalf("unexpected lines: %q", got)
	}
	for _, want := range []string{"\x1b[0;1;38;2;255;0;0;49m", "\x1b[0;4;38;2;0;255;0;48;2;0;0;255m", "\x1b[1;3H"} {
		if !strings.Contains(frame.ANSI, want) {
			t.Fatalf("rendered ANSI missing %q in %q", want, frame.ANSI)
		}
	}
}

func TestANSIPreservesNonASCII(t *testing.T) {
	snapshot := termcore.Snapshot{
		CellRows: 1,
		CellCols: 4,
		Cells: []termcore.StyledCell{
			{Char: '└', FG: colorDefault, BG: colorDefault},
			{Char: '─', FG: colorDefault, BG: colorDefault},
			{Char: 'é', FG: colorDefault, BG: colorDefault},
			{Char: '£', FG: colorDefault, BG: colorDefault},
		},
	}

	frame, err := ANSI(snapshot)
	if err != nil {
		t.Fatalf("ANSI returned error: %v", err)
	}
	if got := strings.Join(frame.Lines, "|"); got != "└─é£" {
		t.Fatalf("non-ASCII characters were not preserved: %q", got)
	}
	if !strings.Contains(frame.ANSI, "└─é£") {
		t.Fatalf("rendered ANSI dropped non-ASCII characters: %q", frame.ANSI)
	}
}

func TestANSISkipsWideContinuationCells(t *testing.T) {
	// A wide glyph plus its continuation column, then a narrow character.
	snapshot := termcore.Snapshot{
		CellRows: 1,
		CellCols: 3,
		Cells: []termcore.StyledCell{
			{Char: '漢', FG: colorDefault, BG: colorDefault},
			{Char: ' ', FG: colorDefault, BG: colorDefault, Continuation: true},
			{Char: 'a', FG: colorDefault, BG: colorDefault},
		},
	}

	frame, err := ANSI(snapshot)
	if err != nil {
		t.Fatalf("ANSI returned error: %v", err)
	}
	if got := strings.Join(frame.Lines, "|"); got != "漢a" {
		t.Fatalf("expected the wide glyph emitted once, got %q", got)
	}
	if count := strings.Count(frame.ANSI, "漢"); count != 1 {
		t.Fatalf("wide glyph emitted %d times, want 1: %q", count, frame.ANSI)
	}
}

func TestANSIRendersGridBeyondOldCellCap(t *testing.T) {
	// 120x40 = 4800 cells, past the removed 4096-cell ceiling. The final row
	// used to be blank because the core truncated the grid in transport.
	const cols, rows = 120, 40
	cells := make([]termcore.StyledCell, 0, cols*rows)
	for i := 0; i < cols*rows; i++ {
		cells = append(cells, termcore.StyledCell{Char: ' ', FG: colorDefault, BG: colorDefault})
	}
	cells[cols*rows-1].Char = 'z'

	frame, err := ANSI(termcore.Snapshot{CellRows: rows, CellCols: cols, Cells: cells})
	if err != nil {
		t.Fatalf("ANSI returned error: %v", err)
	}
	if len(frame.Lines) != rows {
		t.Fatalf("expected %d rendered lines, got %d", rows, len(frame.Lines))
	}
	last := frame.Lines[rows-1]
	if !strings.HasSuffix(last, "z") {
		t.Fatalf("final row lost its content: %q", last)
	}
}
