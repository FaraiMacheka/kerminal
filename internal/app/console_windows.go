//go:build windows

package app

import (
    "bytes"
    "fmt"
    "os"
    "os/exec"
    "strings"
    "syscall"
    "unsafe"

    "gorustterm/internal/config"
)

const (
    enableProcessedInput            = 0x0001
    enableLineInput                 = 0x0002
    enableEchoInput                 = 0x0004
    enableWindowInput               = 0x0008
    enableMouseInput                = 0x0010
    enableQuickEditMode             = 0x0040
    enableExtendedFlags             = 0x0080
    enableVirtualTerminalProcessing = 0x0004

    keyEventType   = 0x0001
    mouseEventType = 0x0002

    mouseMoved   = 0x0001
    doubleClick  = 0x0002
    mouseWheeled = 0x0004

    fromLeft1stButtonPressed = 0x0001
    rightmostButtonPressed   = 0x0002

    shiftPressed   = 0x0010
    leftAltPressed = 0x0002
    rightAltPressed = 0x0001
    leftCtrlPressed = 0x0008
    rightCtrlPressed = 0x0004

    vkBack   = 0x08
    vkTab    = 0x09
    vkReturn = 0x0D
    vkEscape = 0x1B
    vkPrior  = 0x21
    vkNext   = 0x22
    vkEnd    = 0x23
    vkHome   = 0x24
    vkLeft   = 0x25
    vkUp     = 0x26
    vkRight  = 0x27
    vkDown   = 0x28
    vkInsert = 0x2D
    vkDelete = 0x2E
    vkF3     = 0x72
    vkC      = 0x43
    vkF      = 0x46
    vkT      = 0x54
    vkW      = 0x57
)

var (
    kernel32                 = syscall.NewLazyDLL("kernel32.dll")
    procGetConsoleMode       = kernel32.NewProc("GetConsoleMode")
    procSetConsoleMode       = kernel32.NewProc("SetConsoleMode")
    procGetConsoleScreenInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
    procReadConsoleInputW    = kernel32.NewProc("ReadConsoleInputW")
    procSetCurrentConsoleFontEx = kernel32.NewProc("SetCurrentConsoleFontEx")
)

type coord struct {
    X int16
    Y int16
}

type smallRect struct {
    Left   int16
    Top    int16
    Right  int16
    Bottom int16
}

type consoleScreenBufferInfo struct {
    Size              coord
    CursorPosition    coord
    Attributes        uint16
    Window            smallRect
    MaximumWindowSize coord
}

type consoleState struct {
    inHandle  uintptr
    outHandle uintptr
    inMode    uint32
    outMode   uint32
}

type keyEventRecord struct {
    KeyDown         int32
    RepeatCount     uint16
    VirtualKeyCode  uint16
    VirtualScanCode uint16
    UnicodeChar     uint16
    ControlKeyState uint32
}

type mouseEventRecord struct {
    MousePosition   coord
    ButtonState     uint32
    ControlKeyState uint32
    EventFlags      uint32
}

type inputRecord struct {
    EventType uint16
    _         uint16
    Event     [16]byte
}

type consoleFontInfoEx struct {
    Size       uint32
    Font       uint32
    FontSize   coord
    FontFamily uint32
    FontWeight uint32
    FaceName   [32]uint16
}

type shortcut string

type specialKey string

const (
    shortcutNone         shortcut = ""
    shortcutExit         shortcut = "exit"
    shortcutNewTab       shortcut = "new-tab"
    shortcutCloseTab     shortcut = "close-tab"
    shortcutNextTab      shortcut = "next-tab"
    shortcutPrevTab      shortcut = "prev-tab"
    shortcutSearchToggle shortcut = "search-toggle"
    shortcutSearchNext   shortcut = "search-next"
    shortcutSearchPrev   shortcut = "search-prev"
    shortcutScrollUp     shortcut = "scroll-up"
    shortcutScrollDown   shortcut = "scroll-down"
)

const (
    keyNone      specialKey = ""
    keyEnter     specialKey = "enter"
    keyBackspace specialKey = "backspace"
    keyEscape    specialKey = "escape"
    keyTab       specialKey = "tab"
    keyUp        specialKey = "up"
    keyDown      specialKey = "down"
    keyLeft      specialKey = "left"
    keyRight     specialKey = "right"
    keyHome      specialKey = "home"
    keyEnd       specialKey = "end"
    keyInsert    specialKey = "insert"
    keyDelete    specialKey = "delete"
    keyPageUp    specialKey = "page-up"
    keyPageDown  specialKey = "page-down"
)

type inputAction struct {
    Shortcut shortcut
    Key      specialKey
    Text     string
    Mouse    *mouseAction
}

type mouseAction struct {
    Kind  string
    Row   int
    Col   int
    Wheel int
}

func makeConsoleRaw(cfg config.Config) (*consoleState, error) {
    state := &consoleState{inHandle: os.Stdin.Fd(), outHandle: os.Stdout.Fd()}

    if err := getConsoleMode(state.inHandle, &state.inMode); err != nil {
        return nil, fmt.Errorf("read stdin console mode: %w", err)
    }
    if err := getConsoleMode(state.outHandle, &state.outMode); err != nil {
        return nil, fmt.Errorf("read stdout console mode: %w", err)
    }

    inMode := state.inMode | enableWindowInput | enableMouseInput | enableExtendedFlags
    inMode &^= enableLineInput | enableEchoInput | enableProcessedInput | enableQuickEditMode
    if err := setConsoleMode(state.inHandle, inMode); err != nil {
        return nil, fmt.Errorf("set stdin console mode: %w", err)
    }

    outMode := state.outMode | enableVirtualTerminalProcessing
    if err := setConsoleMode(state.outHandle, outMode); err != nil {
        _ = setConsoleMode(state.inHandle, state.inMode)
        return nil, fmt.Errorf("set stdout console mode: %w", err)
    }

    _ = applyConsoleFont(state.outHandle, cfg.Font)
    return state, nil
}

func (s *consoleState) restore() {
    if s == nil {
        return
    }
    _ = setConsoleMode(s.inHandle, s.inMode)
    _ = setConsoleMode(s.outHandle, s.outMode)
}

func applyConsoleFont(handle uintptr, font config.FontConfig) error {
    if strings.TrimSpace(font.Face) == "" || font.Height <= 0 {
        return nil
    }
    info := consoleFontInfoEx{Size: uint32(unsafe.Sizeof(consoleFontInfoEx{})), FontWeight: uint32(font.Weight)}
    info.FontSize = coord{X: font.Width, Y: font.Height}
    face := syscall.StringToUTF16(font.Face)
    copy(info.FaceName[:], face)
    r1, _, err := procSetCurrentConsoleFontEx.Call(handle, 0, uintptr(unsafe.Pointer(&info)))
    if r1 == 0 {
        return err
    }
    return nil
}

func getConsoleMode(handle uintptr, mode *uint32) error {
    r1, _, err := procGetConsoleMode.Call(handle, uintptr(unsafe.Pointer(mode)))
    if r1 == 0 {
        return err
    }
    return nil
}

func setConsoleMode(handle uintptr, mode uint32) error {
    r1, _, err := procSetConsoleMode.Call(handle, uintptr(mode))
    if r1 == 0 {
        return err
    }
    return nil
}

func consoleSize(handle uintptr) (int, int, error) {
    var info consoleScreenBufferInfo
    r1, _, err := procGetConsoleScreenInfo.Call(handle, uintptr(unsafe.Pointer(&info)))
    if r1 == 0 {
        return 0, 0, fmt.Errorf("read console size: %w", err)
    }
    cols := int(info.Window.Right-info.Window.Left) + 1
    rows := int(info.Window.Bottom-info.Window.Top) + 1
    if cols < 1 {
        cols = 1
    }
    if rows < 1 {
        rows = 1
    }
    return cols, rows, nil
}

func readConsoleEvents(cfg config.Config, ch chan<- inputAction, errs chan<- error) {
	var record inputRecord
	var count uint32
	for {
		r1, _, err := procReadConsoleInputW.Call(os.Stdin.Fd(), uintptr(unsafe.Pointer(&record)), 1, uintptr(unsafe.Pointer(&count)))
		if r1 == 0 {
            errs <- fmt.Errorf("read console input: %w", err)
            return
        }
		if count == 0 {
			continue
		}
		actions := inputActionsFromRecord(record, cfg)
		for _, action := range actions {
			ch <- action
		}
	}
}

func inputActionsFromRecord(record inputRecord, cfg config.Config) []inputAction {
	switch record.EventType {
	case keyEventType:
		key := *(*keyEventRecord)(unsafe.Pointer(&record.Event[0]))
		return keyActions(key)
	case mouseEventType:
		mouse := *(*mouseEventRecord)(unsafe.Pointer(&record.Event[0]))
		if action, ok := mouseActionFromRecord(mouse, cfg); ok {
			return []inputAction{{Mouse: &action}}
		}
	}
	return nil
}

func keyActions(key keyEventRecord) []inputAction {
    if key.KeyDown == 0 {
        return nil
    }
    repeat := int(key.RepeatCount)
    if repeat < 1 {
        repeat = 1
    }
    ctrl := key.ControlKeyState&(leftCtrlPressed|rightCtrlPressed) != 0
    alt := key.ControlKeyState&(leftAltPressed|rightAltPressed) != 0
    shift := key.ControlKeyState&shiftPressed != 0

    switch {
    case ctrl && key.VirtualKeyCode == vkC:
        return []inputAction{{Shortcut: shortcutExit}}
    case ctrl && key.VirtualKeyCode == vkT:
        return []inputAction{{Shortcut: shortcutNewTab}}
    case ctrl && key.VirtualKeyCode == vkW:
        return []inputAction{{Shortcut: shortcutCloseTab}}
    case ctrl && key.VirtualKeyCode == vkTab && shift:
        return []inputAction{{Shortcut: shortcutPrevTab}}
    case ctrl && key.VirtualKeyCode == vkTab:
        return []inputAction{{Shortcut: shortcutNextTab}}
    case ctrl && key.VirtualKeyCode == vkF:
        return []inputAction{{Shortcut: shortcutSearchToggle}}
    case key.VirtualKeyCode == vkF3 && shift:
        return []inputAction{{Shortcut: shortcutSearchPrev}}
    case key.VirtualKeyCode == vkF3:
        return []inputAction{{Shortcut: shortcutSearchNext}}
    case key.VirtualKeyCode == vkPrior && shift:
        return []inputAction{{Shortcut: shortcutScrollUp}}
    case key.VirtualKeyCode == vkNext && shift:
        return []inputAction{{Shortcut: shortcutScrollDown}}
    }

    if text := textFromKey(key, ctrl, alt); text != "" {
        actions := make([]inputAction, 0, repeat)
        for i := 0; i < repeat; i++ {
            actions = append(actions, inputAction{Text: text})
        }
        return actions
    }

    switch key.VirtualKeyCode {
    case vkReturn:
        return repeatedAction(repeat, inputAction{Key: keyEnter})
    case vkBack:
        return repeatedAction(repeat, inputAction{Key: keyBackspace})
    case vkEscape:
        return repeatedAction(repeat, inputAction{Key: keyEscape})
    case vkTab:
        return repeatedAction(repeat, inputAction{Key: keyTab})
    case vkUp:
        return repeatedAction(repeat, inputAction{Key: keyUp})
    case vkDown:
        return repeatedAction(repeat, inputAction{Key: keyDown})
    case vkLeft:
        return repeatedAction(repeat, inputAction{Key: keyLeft})
    case vkRight:
        return repeatedAction(repeat, inputAction{Key: keyRight})
    case vkHome:
        return repeatedAction(repeat, inputAction{Key: keyHome})
    case vkEnd:
        return repeatedAction(repeat, inputAction{Key: keyEnd})
    case vkInsert:
        return repeatedAction(repeat, inputAction{Key: keyInsert})
    case vkDelete:
        return repeatedAction(repeat, inputAction{Key: keyDelete})
    case vkPrior:
        return repeatedAction(repeat, inputAction{Key: keyPageUp})
    case vkNext:
        return repeatedAction(repeat, inputAction{Key: keyPageDown})
    }

    return nil
}

func repeatedAction(repeat int, action inputAction) []inputAction {
    actions := make([]inputAction, 0, repeat)
    for i := 0; i < repeat; i++ {
        actions = append(actions, action)
    }
    return actions
}

func textFromKey(key keyEventRecord, ctrl, alt bool) string {
    if ctrl && key.VirtualKeyCode >= 'A' && key.VirtualKeyCode <= 'Z' {
        return string(rune(key.VirtualKeyCode - 'A' + 1))
    }
    if key.UnicodeChar == 0 {
        return ""
    }
    text := string(rune(key.UnicodeChar))
    if alt {
        return "\x1b" + text
    }
    return text
}

func mouseActionFromRecord(mouse mouseEventRecord, cfg config.Config) (mouseAction, bool) {
	row := int(mouse.MousePosition.Y)
	col := int(mouse.MousePosition.X)
	shift := mouse.ControlKeyState&shiftPressed != 0

	switch mouse.EventFlags {
	case 0:
		if cfg.Mouse.ShiftSelect && shift && mouse.ButtonState&fromLeft1stButtonPressed != 0 {
			return mouseAction{Kind: "select-start", Row: row, Col: col}, true
		}
		if cfg.Mouse.RightClickPaste && mouse.ButtonState&rightmostButtonPressed != 0 {
			return mouseAction{Kind: "paste", Row: row, Col: col}, true
		}
		if mouse.ButtonState == 0 {
			return mouseAction{Kind: "select-end", Row: row, Col: col}, true
		}
	case mouseMoved:
		if cfg.Mouse.ShiftSelect && shift && mouse.ButtonState&fromLeft1stButtonPressed != 0 {
			return mouseAction{Kind: "select-update", Row: row, Col: col}, true
		}
	case mouseWheeled:
		delta := int(int16(mouse.ButtonState >> 16))
		if delta > 0 {
            return mouseAction{Kind: "wheel", Wheel: 3}, true
        }
        if delta < 0 {
            return mouseAction{Kind: "wheel", Wheel: -3}, true
        }
    case doubleClick:
		if cfg.Mouse.ShiftSelect && shift {
			return mouseAction{Kind: "select-word", Row: row, Col: col}, true
		}
	}
	return mouseAction{}, false
}

func encodeTerminalInput(action inputAction) []byte {
    if action.Text != "" {
        return []byte(action.Text)
    }
    switch action.Key {
    case keyEnter:
        return []byte("\r")
    case keyBackspace:
        return []byte("\b")
    case keyEscape:
        return []byte("\x1b")
    case keyTab:
        return []byte("\t")
    case keyUp:
        return []byte("\x1b[A")
    case keyDown:
        return []byte("\x1b[B")
    case keyRight:
        return []byte("\x1b[C")
    case keyLeft:
        return []byte("\x1b[D")
    case keyHome:
        return []byte("\x1b[H")
    case keyEnd:
        return []byte("\x1b[F")
    case keyInsert:
        return []byte("\x1b[2~")
    case keyDelete:
        return []byte("\x1b[3~")
    case keyPageUp:
        return []byte("\x1b[5~")
    case keyPageDown:
        return []byte("\x1b[6~")
    default:
        return nil
    }
}

func copyTextToClipboard(text string) error {
    cmd := exec.Command("powershell", "-NoProfile", "-Command", "Set-Clipboard")
    cmd.Stdin = strings.NewReader(text)
    output, err := cmd.CombinedOutput()
    if err != nil {
        return fmt.Errorf("copy to clipboard: %w (%s)", err, bytes.TrimSpace(output))
    }
    return nil
}

func readClipboardText() (string, error) {
    output, err := exec.Command("powershell", "-NoProfile", "-Command", "Get-Clipboard -Raw").CombinedOutput()
    if err != nil {
        return "", fmt.Errorf("read clipboard: %w", err)
    }
    return string(output), nil
}
