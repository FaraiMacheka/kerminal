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
