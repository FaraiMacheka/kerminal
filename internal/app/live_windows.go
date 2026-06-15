//go:build windows

package app

import (
    "fmt"
    "os"
    "strings"
    "time"

    "gorustterm/internal/config"
    "gorustterm/internal/render"
    "gorustterm/internal/session"
    "gorustterm/internal/termcore"
)

type liveTab struct {
    spec          liveLaunchSpec
    handle        *termcore.Session
    scrollback    *scrollbackBuffer
    scrollOffset  int
    disconnected  bool
    exitCode      int32
    snapshot      termcore.Snapshot
    searchPrompt  bool
    searchQuery   string
    searchMatches []searchMatch
    searchIndex   int
    selection     selectionState
    status        string
}

type selectionState struct {
    Active bool
    Start  point
    End    point
}

type point struct {
    Row int
    Col int
}

func RunLive(opts LiveOptions) error {
    cfg, err := openDefaultConfig()
    if err != nil {
        return fmt.Errorf("load config: %w", err)
    }
    outDir := outputDir()
    if err := maybeShowStartupBanner(outDir, os.Stdout); err != nil {
        return err
    }
    spec, err := resolveLiveLaunch(cfg, opts, os.Stdin, os.Stdout)
    if err != nil {
        return err
    }

    runtime, err := termcore.Load()
    if err != nil {
        return fmt.Errorf("load rust core: %w", err)
    }
    defer runtime.Close()

    tab, err := newLiveTab(runtime, cfg, spec)
    if err != nil {
        return err
    }
    tabs := []*liveTab{tab}
    active := 0
    theme := themeByName(cfg.Theme)

    console, err := makeConsoleRaw(cfg)
    if err != nil {
        return err
    }
    defer console.restore()

    if _, err := os.Stdout.WriteString("\x1b[?1049h\x1b[?25l"); err != nil {
        return fmt.Errorf("enter alternate screen: %w", err)
    }
    defer os.Stdout.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")

    cols, rows, err := consoleSize(console.outHandle)
    if err != nil {
        return err
    }
    liveRows := maxInt(1, rows-1)
    for _, item := range tabs {
        if err := resizeLiveSession(item.handle, liveRows, cols); err != nil {
            return err
        }
    }

    inputActions := make(chan inputAction, 32)
    inputErrs := make(chan error, 1)
	go readConsoleEvents(cfg, inputActions, inputErrs)

    ticker := time.NewTicker(33 * time.Millisecond)
    defer ticker.Stop()

    for {
        select {
        case action := <-inputActions:
            if len(tabs) == 0 {
                return nil
            }
            current := tabs[active]
            switch {
            case action.Shortcut == shortcutExit:
                return nil
            case action.Shortcut == shortcutNewTab:
                duplicate, err := newLiveTab(runtime, cfg, current.spec)
                if err != nil {
                    current.status = err.Error()
                    break
                }
                if err := resizeLiveSession(duplicate.handle, liveRows, cols); err != nil {
                    return err
                }
                tabs = append(tabs, duplicate)
                active = len(tabs) - 1
            case action.Shortcut == shortcutCloseTab:
                if err := closeLiveTab(tabs[active]); err != nil {
                    return err
                }
                tabs = append(tabs[:active], tabs[active+1:]...)
                if len(tabs) == 0 {
                    return nil
                }
                if active >= len(tabs) {
                    active = len(tabs) - 1
                }
            case action.Shortcut == shortcutNextTab:
                active = (active + 1) % len(tabs)
            case action.Shortcut == shortcutPrevTab:
                active = (active - 1 + len(tabs)) % len(tabs)
            case action.Shortcut == shortcutSearchToggle:
                current.searchPrompt = true
                current.status = "Search mode: type a query and press Enter"
            case action.Shortcut == shortcutSearchNext:
                jumpSearch(current, liveRows, 1)
            case action.Shortcut == shortcutSearchPrev:
                jumpSearch(current, liveRows, -1)
            case action.Shortcut == shortcutScrollUp:
                current.scrollOffset += liveRows
            case action.Shortcut == shortcutScrollDown:
                current.scrollOffset -= liveRows
                if current.scrollOffset < 0 {
                    current.scrollOffset = 0
                }
            case action.Mouse != nil:
                if err := handleMouseAction(current, action.Mouse); err != nil {
                    current.status = err.Error()
                }
            default:
                exit, err := handleLiveInput(runtime, current, action, liveRows)
                if err != nil {
                    return err
                }
                if exit {
                    if len(tabs) == 1 {
                        return nil
                    }
                    if err := closeLiveTab(tabs[active]); err != nil {
                        return err
                    }
                    tabs = append(tabs[:active], tabs[active+1:]...)
                    if active >= len(tabs) {
                        active = len(tabs) - 1
                    }
                }
            }
        case err := <-inputErrs:
            return err
        case <-ticker.C:
            newCols, newRows, err := consoleSize(console.outHandle)
            if err != nil {
                return err
            }
            liveRows = maxInt(1, newRows-1)
            if newCols != cols || newRows != rows {
                cols, rows = newCols, newRows
                for _, item := range tabs {
                    if err := resizeLiveSession(item.handle, liveRows, cols); err != nil {
                        return err
                    }
                }
            }

            for _, item := range tabs {
                snapshot, err := item.handle.Snapshot()
                if err != nil {
                    return fmt.Errorf("snapshot live session: %w", err)
                }
                item.snapshot = snapshot
                item.scrollback.Update(snapshot.GridLines, liveRows)
                if !snapshot.Running {
                    item.disconnected = true
                    item.exitCode = snapshot.ExitCode
                }
                refreshSearch(item, liveRows)
            }
            if err := renderTabsFrame(tabs, active, cols, liveRows, theme); err != nil {
                return err
            }
        }
    }
}

func newLiveTab(runtime *termcore.Runtime, cfg config.Config, spec liveLaunchSpec) (*liveTab, error) {
    handle, err := startLiveSession(runtime, spec)
    if err != nil {
        return nil, err
    }
    return &liveTab{spec: spec, handle: handle, scrollback: newScrollbackBuffer(cfg.Scrollback)}, nil
}

func closeLiveTab(tab *liveTab) error {
    if tab == nil || tab.handle == nil {
        return nil
    }
    return tab.handle.Close()
}

func handleLiveInput(runtime *termcore.Runtime, tab *liveTab, action inputAction, liveRows int) (bool, error) {
    if tab.searchPrompt {
        switch {
        case action.Key == keyEscape:
            tab.searchPrompt = false
            tab.status = ""
        case action.Key == keyBackspace:
            if len(tab.searchQuery) > 0 {
                _, size := lastRune(tab.searchQuery)
                tab.searchQuery = tab.searchQuery[:len(tab.searchQuery)-size]
            }
            refreshSearch(tab, liveRows)
        case action.Key == keyEnter:
            tab.searchPrompt = false
            refreshSearch(tab, liveRows)
            jumpSearch(tab, liveRows, 1)
        case action.Text != "":
            tab.searchQuery += action.Text
            refreshSearch(tab, liveRows)
        }
        return false, nil
    }

    if tab.disconnected {
        switch strings.ToLower(action.Text) {
        case "r":
            if !tab.spec.AllowReconnect {
                return false, nil
            }
            if err := reconnectTab(runtime, tab); err != nil {
                return false, err
            }
            return false, nil
        case "q":
            return true, nil
        }
    }

    payload := encodeTerminalInput(action)
    if len(payload) == 0 {
        return false, nil
    }
    tab.scrollOffset = 0
    tab.selection = selectionState{}
    if err := tab.handle.WriteInput(string(payload)); err != nil {
        return false, fmt.Errorf("write input to live session: %w", err)
    }
    return false, nil
}

func reconnectTab(runtime *termcore.Runtime, tab *liveTab) error {
    if tab.handle != nil {
        _ = tab.handle.Close()
    }
    handle, err := startLiveSession(runtime, tab.spec)
    if err != nil {
        return err
    }
    tab.handle = handle
    tab.scrollback = newScrollbackBuffer(tab.scrollback.capacity)
    tab.scrollOffset = 0
    tab.disconnected = false
    tab.exitCode = -1
    tab.selection = selectionState{}
    return nil
}

func handleMouseAction(tab *liveTab, action *mouseAction) error {
    if action == nil || tab == nil {
        return nil
    }
    switch action.Kind {
    case "wheel":
        tab.scrollOffset += -action.Wheel
        if tab.scrollOffset < 0 {
            tab.scrollOffset = 0
        }
    case "paste":
        text, err := readClipboardText()
        if err != nil {
            return err
        }
        tab.scrollOffset = 0
        return tab.handle.WriteInput(text)
    case "select-start":
        tab.selection = selectionState{Active: true, Start: point{Row: action.Row, Col: action.Col}, End: point{Row: action.Row, Col: action.Col}}
    case "select-update":
        if tab.selection.Active {
            tab.selection.End = point{Row: action.Row, Col: action.Col}
        }
    case "select-word":
        tab.selection = selectionState{Active: true, Start: point{Row: action.Row, Col: 0}, End: point{Row: action.Row, Col: 4096}}
        fallthrough
    case "select-end":
        if !tab.selection.Active {
            return nil
        }
        if action.Kind == "select-end" {
            tab.selection.End = point{Row: action.Row, Col: action.Col}
        }
        lines, _ := viewWindow(tab, maxInt(1, int(tab.snapshot.CellRows)))
        text := selectedText(lines, tab.selection)
        if strings.TrimSpace(text) == "" {
            tab.selection = selectionState{}
            return nil
        }
        if err := copyTextToClipboard(text); err != nil {
            return err
        }
        tab.status = fmt.Sprintf("Copied %d character(s) to the clipboard", len(text))
        tab.selection.Active = false
    }
    return nil
}

func refreshSearch(tab *liveTab, rows int) {
    if tab == nil {
        return
    }
    tab.searchMatches = findSearchMatches(tab.scrollback.Combined(), tab.searchQuery)
    if len(tab.searchMatches) == 0 {
        tab.searchIndex = 0
        if strings.TrimSpace(tab.searchQuery) != "" {
            tab.status = fmt.Sprintf("No matches for %q", tab.searchQuery)
        }
        return
    }
    if tab.searchIndex >= len(tab.searchMatches) {
        tab.searchIndex = len(tab.searchMatches) - 1
    }
    focusMatch(tab, rows)
}

func jumpSearch(tab *liveTab, rows, delta int) {
    if tab == nil || len(tab.searchMatches) == 0 {
        return
    }
    tab.searchIndex = (tab.searchIndex + delta + len(tab.searchMatches)) % len(tab.searchMatches)
    focusMatch(tab, rows)
}

func focusMatch(tab *liveTab, rows int) {
    combined := tab.scrollback.Combined()
    if len(combined) == 0 || len(tab.searchMatches) == 0 {
        return
    }
    match := tab.searchMatches[tab.searchIndex]
    offset := len(combined) - (match.Line + 1 + rows/2)
    if offset < 0 {
        offset = 0
    }
    tab.scrollOffset = offset
    tab.status = fmt.Sprintf("Search %d/%d for %q", tab.searchIndex+1, len(tab.searchMatches), tab.searchQuery)
}

func viewWindow(tab *liveTab, rows int) ([]string, int) {
    combined := tab.scrollback.Combined()
    if len(combined) == 0 {
        return normalizeLines(nil, rows), 0
    }
    maxOffset := len(combined) - rows
    if maxOffset < 0 {
        maxOffset = 0
    }
    offset := tab.scrollOffset
    if offset < 0 {
        offset = 0
    }
    if offset > maxOffset {
        offset = maxOffset
    }
    end := len(combined) - offset
    start := end - rows
    if start < 0 {
        start = 0
    }
    return normalizeLines(combined[start:end], rows), start
}

func renderTabsFrame(tabs []*liveTab, active, cols, rows int, theme liveTheme) error {
    if len(tabs) == 0 {
        return nil
    }
    current := tabs[active]
    lines, startLine := viewWindow(current, rows)
    useTextView := current.scrollOffset > 0 || strings.TrimSpace(current.searchQuery) != "" || current.selection.Active || current.selection.Start != current.selection.End

    var body string
    if !useTextView {
        frame, err := render.ANSI(current.snapshot)
        if err != nil {
            return fmt.Errorf("render live snapshot: %w", err)
        }
        body = frame.ANSI
    } else {
        body = renderTextView(lines, cols, startLine, current, theme)
    }

    status := buildStatusLine(tabs, active, cols, rows, theme)
    _, err := os.Stdout.WriteString("\x1b[H" + body + status)
    return err
}

func renderTextView(lines []string, cols, startLine int, tab *liveTab, theme liveTheme) string {
    var output strings.Builder
    output.WriteString("\x1b[H\x1b[0m")
    for row := 0; row < len(lines); row++ {
        lineRunes := []rune(lines[row])
        for col := 0; col < cols; col++ {
            ch := ' '
            if col < len(lineRunes) {
                ch = lineRunes[col]
            }
            fg := uint32(0xffffffff)
            bg := uint32(0xffffffff)
            if highlightedAt(tab, startLine+row, col) {
                fg = theme.SearchFG
                bg = theme.SearchBG
            }
            if selectedAt(tab.selection, row, col) {
                fg = theme.SelectionFG
                bg = theme.SelectionBG
            }
            if bg != 0xffffffff {
                output.WriteString(colorSequence(fg, bg))
                output.WriteRune(ch)
                output.WriteString("\x1b[0m")
            } else {
                output.WriteRune(ch)
            }
        }
        if row+1 < len(lines) {
            output.WriteByte('\n')
        }
    }
    return output.String()
}

func highlightedAt(tab *liveTab, globalRow, col int) bool {
    for _, match := range tab.searchMatches {
        if match.Line == globalRow && col >= match.Start && col < match.End {
            return true
        }
    }
    return false
}

func selectedAt(selection selectionState, row, col int) bool {
    if selection.Start == selection.End && !selection.Active {
        return false
    }
    start, end := normalizeSelection(selection)
    if row < start.Row || row > end.Row {
        return false
    }
    if start.Row == end.Row {
        return col >= start.Col && col < end.Col
    }
    if row == start.Row {
        return col >= start.Col
    }
    if row == end.Row {
        return col < end.Col
    }
    return true
}

func normalizeSelection(selection selectionState) (point, point) {
    start, end := selection.Start, selection.End
    if end.Row < start.Row || (end.Row == start.Row && end.Col < start.Col) {
        start, end = end, start
    }
    return start, end
}

func selectedText(lines []string, selection selectionState) string {
    start, end := normalizeSelection(selection)
    var parts []string
    for row := start.Row; row <= end.Row && row < len(lines); row++ {
        if row < 0 {
            continue
        }
        lineRunes := []rune(lines[row])
        from := 0
        to := len(lineRunes)
        if row == start.Row {
            from = minInt(start.Col, len(lineRunes))
        }
        if row == end.Row {
            to = minInt(end.Col, len(lineRunes))
        }
        if from > to {
            from = to
        }
        parts = append(parts, string(lineRunes[from:to]))
    }
    return strings.Join(parts, "\r\n")
}

func buildStatusLine(tabs []*liveTab, active, cols, rows int, theme liveTheme) string {
    var parts []string
    for i, tab := range tabs {
        label := tab.spec.DisplayName
        if label == "" {
            label = tab.spec.Definition.Name
        }
        marker := " "
        if i == active {
            marker = "*"
        }
        parts = append(parts, fmt.Sprintf("%s%d:%s", marker, i+1, label))
    }
    current := tabs[active]
    status := strings.Join(parts, "  ")
    status += fmt.Sprintf("  | scroll=%d", current.scrollOffset)
    if current.searchPrompt {
        status += fmt.Sprintf("  | search> %s", current.searchQuery)
    } else if current.status != "" {
        status += "  | " + current.status
    } else if current.disconnected {
        if current.spec.AllowReconnect {
            status += fmt.Sprintf("  | disconnected exit=%d  R reconnect  Q close tab", current.exitCode)
        } else {
            status += fmt.Sprintf("  | exited exit=%d", current.exitCode)
        }
    } else {
        status += "  | Ctrl+T new tab  Ctrl+W close  Ctrl+Tab switch  Ctrl+F search  Shift+Drag copy  Right click paste"
    }
    status = trimToWidth(status, cols)
    if len([]rune(status)) < cols {
        status += strings.Repeat(" ", cols-len([]rune(status)))
    }
    return fmt.Sprintf("\x1b[%d;1H%s%s\x1b[0m", rows+1, colorSequence(theme.StatusFG, theme.StatusBG), status)
}

func colorSequence(fg, bg uint32) string {
    fr := (fg >> 16) & 0xff
    fgG := (fg >> 8) & 0xff
    fb := fg & 0xff
    br := (bg >> 16) & 0xff
    bgG := (bg >> 8) & 0xff
    bb := bg & 0xff
    return fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm", fr, fgG, fb, br, bgG, bb)
}

func lastRune(text string) (rune, int) {
    runes := []rune(text)
    if len(runes) == 0 {
        return 0, 0
    }
    last := runes[len(runes)-1]
    return last, len(string(last))
}

func startLiveSession(runtime *termcore.Runtime, spec liveLaunchSpec) (*termcore.Session, error) {
    if spec.Definition.Type == session.TypeSSH {
        handle, err := runtime.NewCommandSession(spec.Command)
        if err != nil {
            return nil, fmt.Errorf("create rust ssh session: %w", err)
        }
        return handle, nil
    }
    handle, err := runtime.NewSession()
    if err != nil {
        return nil, fmt.Errorf("create rust local session: %w", err)
    }
    return handle, nil
}

func resizeLiveSession(handle *termcore.Session, rows, cols int) error {
    if err := handle.Resize(uint16(rows), uint16(cols)); err != nil {
        return fmt.Errorf("resize live session: %w", err)
    }
    return nil
}

func trimToWidth(text string, width int) string {
    if width <= 0 {
        return ""
    }
    runes := []rune(text)
    if len(runes) > width {
        return string(runes[:width])
    }
    return text
}

func maxInt(a, b int) int {
    if a > b {
        return a
    }
    return b
}

func minInt(a, b int) int {
    if a < b {
        return a
    }
    return b
}
