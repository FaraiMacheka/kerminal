package app

type scrollbackBuffer struct {
    capacity int
    history  []string
    current  []string
}

func newScrollbackBuffer(capacity int) *scrollbackBuffer {
    if capacity < 0 {
        capacity = 0
    }
    return &scrollbackBuffer{capacity: capacity}
}

// Append records lines that have scrolled off the top. The terminal core
// reports these exactly, so no inference is involved and no line is lost when
// output arrives faster than the poll interval.
func (b *scrollbackBuffer) Append(lines ...string) {
    b.appendHistory(lines...)
}

// SetCurrent replaces the visible screen contents.
func (b *scrollbackBuffer) SetCurrent(lines []string, rows int) {
    b.current = normalizeLines(lines, rows)
}

func (b *scrollbackBuffer) Combined() []string {
    combined := make([]string, 0, len(b.history)+len(b.current))
    combined = append(combined, b.history...)
    combined = append(combined, b.current...)
    return combined
}

func (b *scrollbackBuffer) View(rows, offset int) []string {
    if rows <= 0 {
        return nil
    }

    combined := b.Combined()
    if len(combined) == 0 {
        return normalizeLines(nil, rows)
    }

    maxOffset := len(combined) - rows
    if maxOffset < 0 {
        maxOffset = 0
    }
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

    return normalizeLines(combined[start:end], rows)
}

func (b *scrollbackBuffer) appendHistory(lines ...string) {
    if b.capacity == 0 || len(lines) == 0 {
        return
    }
    b.history = append(b.history, lines...)
    if overflow := len(b.history) - b.capacity; overflow > 0 {
        b.history = append([]string(nil), b.history[overflow:]...)
    }
}

func normalizeLines(lines []string, rows int) []string {
    if rows <= 0 {
        return nil
    }

    out := make([]string, rows)
    start := len(lines) - rows
    if start < 0 {
        start = 0
    }
    copy(out[rows-(len(lines)-start):], lines[start:])
    return out
}
