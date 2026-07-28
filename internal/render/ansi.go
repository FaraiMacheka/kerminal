package render

import (
	"fmt"
	"strings"

	"gorustterm/internal/termcore"
)

const (
	attrBold      uint16 = 1 << 0
	attrItalic    uint16 = 1 << 1
	attrUnderline uint16 = 1 << 2
	attrInverse   uint16 = 1 << 3
	colorDefault  uint32 = 0xffff_ffff
)

type Frame struct {
	Rows  uint16
	Cols  uint16
	ANSI  string
	Lines []string
}

func ANSI(snapshot termcore.Snapshot) (Frame, error) {
	if snapshot.CellRows == 0 || snapshot.CellCols == 0 {
		return Frame{}, fmt.Errorf("snapshot has no cells to render")
	}

	width := int(snapshot.CellCols)
	height := int(snapshot.CellRows)
	expected := width * height
	cells := snapshot.Cells
	if len(cells) < expected {
		padded := make([]termcore.StyledCell, expected)
		copy(padded, cells)
		for i := len(cells); i < expected; i++ {
			padded[i] = termcore.StyledCell{Char: ' ', FG: colorDefault, BG: colorDefault}
		}
		cells = padded
	} else if len(cells) > expected {
		cells = cells[:expected]
	}

	lines := make([]string, 0, height)
	var line strings.Builder
	for row := 0; row < height; row++ {
		start := row * width
		line.Reset()
		for col := 0; col < width; col++ {
			cell := cells[start+col]
			// The trailing column of a wide glyph carries no character of its
			// own; the leading cell already contributed it.
			if cell.Continuation {
				continue
			}
			ch := cell.Char
			if ch == 0 {
				ch = ' '
			}
			line.WriteRune(ch)
		}
		lines = append(lines, strings.TrimRight(line.String(), " "))
	}

	var ansi strings.Builder
	ansi.WriteString("\x1b[H\x1b[0m")
	current := termcore.StyledCell{FG: colorDefault, BG: colorDefault}
	for row := 0; row < height; row++ {
		start := row * width
		for col := 0; col < width; col++ {
			cell := cells[start+col]
			// Skip the trailing column of a wide glyph: the host console
			// already advanced two columns when it drew the leading cell, so
			// emitting anything here would duplicate the character and shift
			// the rest of the row.
			if cell.Continuation {
				continue
			}
			if cell.Char == 0 {
				cell.Char = ' '
			}
			if cell.FG != current.FG || cell.BG != current.BG || cell.Attributes != current.Attributes {
				ansi.WriteString(sgr(cell))
				current = cell
			}
			ansi.WriteRune(cell.Char)
		}
		ansi.WriteString("\x1b[0m")
		current = termcore.StyledCell{FG: colorDefault, BG: colorDefault}
		if row+1 < height {
			ansi.WriteByte('\n')
		}
	}
	if snapshot.CursorVisible {
		ansi.WriteString(fmt.Sprintf("\x1b[%d;%dH", snapshot.CursorRow+1, snapshot.CursorCol+1))
	}

	return Frame{Rows: snapshot.CellRows, Cols: snapshot.CellCols, ANSI: ansi.String(), Lines: lines}, nil
}

func sgr(cell termcore.StyledCell) string {
	parts := []string{"0"}
	if cell.Attributes&attrBold != 0 {
		parts = append(parts, "1")
	}
	if cell.Attributes&attrItalic != 0 {
		parts = append(parts, "3")
	}
	if cell.Attributes&attrUnderline != 0 {
		parts = append(parts, "4")
	}
	if cell.Attributes&attrInverse != 0 {
		parts = append(parts, "7")
	}
	parts = append(parts, colorSGR("38", cell.FG))
	parts = append(parts, colorSGR("48", cell.BG))
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

func colorSGR(prefix string, color uint32) string {
	if color == colorDefault {
		if prefix == "38" {
			return "39"
		}
		return "49"
	}
	r := (color >> 16) & 0xff
	g := (color >> 8) & 0xff
	b := color & 0xff
	return fmt.Sprintf("%s;2;%d;%d;%d", prefix, r, g, b)
}
