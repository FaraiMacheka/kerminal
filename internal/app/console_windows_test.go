//go:build windows

package app

import (
	"testing"

	"gorustterm/internal/config"
)

func TestMouseActionFromRecordHonorsRightClickPasteConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Mouse.RightClickPaste = false

	action, ok := mouseActionFromRecord(mouseEventRecord{
		MousePosition: coord{X: 4, Y: 2},
		ButtonState:   rightmostButtonPressed,
	}, cfg)
	if ok {
		t.Fatalf("mouseActionFromRecord() = %#v, true, want no action when right-click paste is disabled", action)
	}
}

func TestMouseActionFromRecordHonorsShiftSelectConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Mouse.ShiftSelect = false

	action, ok := mouseActionFromRecord(mouseEventRecord{
		MousePosition:   coord{X: 3, Y: 1},
		ButtonState:     fromLeft1stButtonPressed,
		ControlKeyState: shiftPressed,
	}, cfg)
	if ok {
		t.Fatalf("mouseActionFromRecord() = %#v, true, want no action when shift-select is disabled", action)
	}
}
