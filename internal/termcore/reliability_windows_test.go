//go:build windows && cgo

package termcore

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const waitStep = 50 * time.Millisecond

func TestCommandSessionReportsExitCode(t *testing.T) {
	runtime := mustLoadRuntime(t)
	session := mustCommandSession(t, runtime, "cmd.exe", "/c", "exit /b 7")
	defer session.Close()

	snapshot := waitForSnapshot(t, session, 3*time.Second, func(snapshot Snapshot) bool {
		return !snapshot.Running
	})
	if snapshot.ExitCode != 7 {
		t.Fatalf("ExitCode = %d, want 7", snapshot.ExitCode)
	}
}

func TestCommandSessionCapturesUnicodeAnsiAndLongOutput(t *testing.T) {
	runtime := mustLoadRuntime(t)
	command := strings.Join([]string{
		"[Console]::OutputEncoding=[Text.UTF8Encoding]::UTF8",
		"1..120 | ForEach-Object { Write-Output ('LINE' + $_) }",
		"Write-Output 'UNICODE cafe'",
		"Write-Output ([char]27 + '[31mRED' + [char]27 + '[0m')",
	}, "; ")
	session := mustCommandSession(t, runtime, "powershell.exe", "-NoLogo", "-NoProfile", "-Command", command)
	defer session.Close()

	snapshot := waitForSnapshot(t, session, 5*time.Second, func(snapshot Snapshot) bool {
		return strings.Contains(snapshot.Preview, "RED") || gridContains(snapshot, "RED")
	})
	if !strings.Contains(snapshot.Preview, "LINE120") && !gridContains(snapshot, "LINE120") {
		t.Fatalf("snapshot missing LINE120; preview=%q grid=%q", snapshot.Preview, snapshot.GridLines)
	}
	if !strings.Contains(snapshot.Preview, "UNICODE") && !gridContains(snapshot, "UNICODE") {
		t.Fatalf("snapshot missing unicode workload marker; preview=%q grid=%q", snapshot.Preview, snapshot.GridLines)
	}
	if !containsStyledText(snapshot, "RED") {
		t.Fatalf("snapshot did not preserve styled RED cells; grid=%q", snapshot.GridLines)
	}
}

func TestCommandSessionPreservesNonASCIIThroughFFI(t *testing.T) {
	runtime := mustLoadRuntime(t)
	// Built from char codes so the test does not depend on the encoding of
	// this source file: e-acute, a box-drawing dash, and a pound sign.
	command := strings.Join([]string{
		"[Console]::OutputEncoding=[Text.UTF8Encoding]::UTF8",
		"Write-Output ('MARK' + [char]0x00E9 + [char]0x2500 + [char]0x00A3 + 'END')",
	}, "; ")
	session := mustCommandSession(t, runtime, "powershell.exe", "-NoLogo", "-NoProfile", "-Command", command)
	defer session.Close()

	snapshot := waitForSnapshot(t, session, 8*time.Second, func(snapshot Snapshot) bool {
		return gridContains(snapshot, "END")
	})
	const want = "MARKé─£END"
	if !gridContains(snapshot, want) {
		t.Fatalf("non-ASCII characters did not survive the snapshot; want %q in grid=%q", want, snapshot.GridLines)
	}
	if gridContains(snapshot, "MARK???END") {
		t.Fatalf("non-ASCII characters were downgraded to '?'; grid=%q", snapshot.GridLines)
	}
}

func TestSnapshotDeliversGridBeyondOldCellCap(t *testing.T) {
	runtime := mustLoadRuntime(t)
	session := mustCommandSession(t, runtime, "cmd.exe", "/K", "echo BIG_GRID_READY")
	defer session.Close()

	waitForSnapshot(t, session, 5*time.Second, func(snapshot Snapshot) bool {
		return gridContains(snapshot, "BIG_GRID_READY") || strings.Contains(snapshot.Preview, "BIG_GRID_READY")
	})

	// 200x60 = 12,000 cells, nearly 3x the removed 4096-cell ceiling. This
	// also forces the Go bridge to grow its buffers and retry.
	const rows, cols = 60, 200
	if err := session.Resize(rows, cols); err != nil {
		t.Fatalf("Resize(%d, %d) error = %v", rows, cols, err)
	}
	snapshot := waitForSnapshot(t, session, 5*time.Second, func(snapshot Snapshot) bool {
		return snapshot.CellRows == rows && snapshot.CellCols == cols
	})

	if got, want := len(snapshot.Cells), rows*cols; got != want {
		t.Fatalf("snapshot delivered %d cells, want %d (grid was truncated)", got, want)
	}
	if got := len(snapshot.GridLines); got != rows {
		t.Fatalf("snapshot delivered %d grid lines, want %d", got, rows)
	}
}

func TestScrollbackRetainsEveryLineOfAFastBurst(t *testing.T) {
	const total = 500
	runtime := mustLoadRuntime(t)
	// Emit far more lines than fit on screen, as fast as the shell will go.
	// Under snapshot-diff inference most of these were unrecoverable.
	command := strings.Join([]string{
		"[Console]::OutputEncoding=[Text.UTF8Encoding]::UTF8",
		"1..500 | ForEach-Object { Write-Output ('BURST{0:D3}' -f $_) }",
		"Write-Output 'BURST_DONE'",
	}, "; ")
	session := mustCommandSession(t, runtime, "powershell.exe", "-NoLogo", "-NoProfile", "-Command", command)
	defer session.Close()

	if err := session.Resize(24, 80); err != nil {
		t.Fatalf("Resize() error = %v", err)
	}

	// Drain continuously while the burst runs, exactly as the live loop does.
	seen := make([]string, 0, total+64)
	deadline := time.Now().Add(20 * time.Second)
	done := false
	for time.Now().Before(deadline) && !done {
		lines, dropped, err := session.DrainScrollback()
		if err != nil {
			t.Fatalf("DrainScrollback() error = %v", err)
		}
		if dropped != 0 {
			t.Fatalf("core dropped %d scrollback line(s)", dropped)
		}
		seen = append(seen, lines...)

		snapshot, err := session.Snapshot()
		if err != nil {
			t.Fatalf("Snapshot() error = %v", err)
		}
		for _, line := range append(append([]string(nil), seen...), snapshot.GridLines...) {
			if strings.Contains(line, "BURST_DONE") {
				done = true
				break
			}
		}
		if !done {
			time.Sleep(waitStep)
		}
	}
	if !done {
		t.Fatalf("burst did not complete in time; captured %d scrollback line(s)", len(seen))
	}

	// Final drain, then combine history with whatever is still on screen.
	tail, _, err := session.DrainScrollback()
	if err != nil {
		t.Fatalf("final DrainScrollback() error = %v", err)
	}
	seen = append(seen, tail...)
	snapshot, err := session.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}
	all := append(seen, snapshot.GridLines...)

	present := make(map[string]bool, len(all))
	for _, line := range all {
		for _, field := range strings.Fields(line) {
			present[field] = true
		}
	}
	var missing []string
	for i := 1; i <= total; i++ {
		marker := fmt.Sprintf("BURST%03d", i)
		if !present[marker] {
			missing = append(missing, marker)
		}
	}
	if len(missing) > 0 {
		show := missing
		if len(show) > 10 {
			show = show[:10]
		}
		t.Fatalf("%d of %d burst lines were lost (first missing: %v); captured %d scrollback lines",
			len(missing), total, show, len(seen))
	}

	// A 24-row screen can hold only a fraction of the burst, so the bulk must
	// have come from retained scrollback. Without this the test could pass on
	// the visible grid alone and prove nothing.
	if len(seen) < total-int(snapshot.CellRows)-16 {
		t.Fatalf("only %d line(s) came from scrollback; the screen cannot account for %d markers",
			len(seen), total)
	}
	t.Logf("recovered %d line(s) from scrollback, %d rows on screen", len(seen), snapshot.CellRows)
}

func TestAlternateScreenOutputStaysOutOfScrollback(t *testing.T) {
	runtime := mustLoadRuntime(t)
	// Write real output, then switch to the alternate screen and scroll
	// heavily there, as a full-screen program would.
	command := strings.Join([]string{
		"[Console]::OutputEncoding=[Text.UTF8Encoding]::UTF8",
		"1..60 | ForEach-Object { Write-Output ('REAL{0:D3}' -f $_) }",
		"Write-Output ([char]27 + '[?1049h')",
		"1..60 | ForEach-Object { Write-Output ('TUINOISE{0:D3}' -f $_) }",
		"Write-Output ([char]27 + '[?1049l')",
		"Write-Output 'ALT_DONE'",
	}, "; ")
	session := mustCommandSession(t, runtime, "powershell.exe", "-NoLogo", "-NoProfile", "-Command", command)
	defer session.Close()

	if err := session.Resize(24, 80); err != nil {
		t.Fatalf("Resize() error = %v", err)
	}

	var history []string
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		lines, _, err := session.DrainScrollback()
		if err != nil {
			t.Fatalf("DrainScrollback() error = %v", err)
		}
		history = append(history, lines...)
		snapshot, err := session.Snapshot()
		if err != nil {
			t.Fatalf("Snapshot() error = %v", err)
		}
		if !snapshot.Running {
			break
		}
		time.Sleep(waitStep)
	}
	tail, _, err := session.DrainScrollback()
	if err != nil {
		t.Fatalf("final DrainScrollback() error = %v", err)
	}
	history = append(history, tail...)

	joined := strings.Join(history, "\n")
	if strings.Contains(joined, "TUINOISE") {
		t.Fatalf("alternate-screen output leaked into scrollback history")
	}
	if !strings.Contains(joined, "REAL001") {
		t.Fatalf("real pre-alt-screen output missing from scrollback; captured %d lines", len(history))
	}
}

func TestCommandSessionSurvivesResizeStorm(t *testing.T) {
	runtime := mustLoadRuntime(t)
	session := mustCommandSession(t, runtime, "cmd.exe", "/K", "echo RESIZE_READY")
	defer session.Close()

	waitForSnapshot(t, session, 3*time.Second, func(snapshot Snapshot) bool {
		return strings.Contains(snapshot.Preview, "RESIZE_READY") || gridContains(snapshot, "RESIZE_READY")
	})

	sizes := []struct {
		rows uint16
		cols uint16
	}{
		{10, 40},
		{30, 100},
		{5, 20},
		{40, 120},
		{24, 80},
	}
	for _, size := range sizes {
		if err := session.Resize(size.rows, size.cols); err != nil {
			t.Fatalf("Resize(%d, %d) error = %v", size.rows, size.cols, err)
		}
		snapshot := waitForSnapshot(t, session, time.Second, func(snapshot Snapshot) bool {
			return snapshot.Rows == size.rows && snapshot.Cols == size.cols && snapshot.CellRows == size.rows && snapshot.CellCols == size.cols
		})
		if snapshot.Rows != size.rows || snapshot.Cols != size.cols {
			t.Fatalf("snapshot size = %dx%d, want %dx%d", snapshot.Rows, snapshot.Cols, size.rows, size.cols)
		}
	}
}

func TestSystemSSHLaunchesThroughCommandSession(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skipf("ssh not on PATH: %v", err)
	}

	runtime := mustLoadRuntime(t)
	session := mustCommandSession(t, runtime, "ssh", "-V")
	defer session.Close()

	snapshot := waitForSnapshot(t, session, 3*time.Second, func(snapshot Snapshot) bool {
		return strings.Contains(strings.ToLower(snapshot.Preview), "openssh") || gridContainsFold(snapshot, "openssh") || !snapshot.Running
	})
	if !strings.Contains(strings.ToLower(snapshot.Preview), "openssh") && !gridContainsFold(snapshot, "openssh") {
		t.Fatalf("ssh command did not produce OpenSSH version output; preview=%q grid=%q exit=%d", snapshot.Preview, snapshot.GridLines, snapshot.ExitCode)
	}
}

func TestLocalShellAcceptsInputAndExits(t *testing.T) {
	runtime := mustLoadRuntime(t)
	session, err := runtime.NewSession()
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}
	defer session.Close()

	if err := session.Resize(20, 80); err != nil {
		t.Fatalf("Resize() error = %v", err)
	}
	waitForSnapshot(t, session, 5*time.Second, func(snapshot Snapshot) bool {
		return strings.Contains(snapshot.Preview, ">") || gridContains(snapshot, ">")
	})
	if err := session.WriteInput("echo LOCAL_READY\r\n"); err != nil {
		t.Fatalf("WriteInput(echo) error = %v", err)
	}
	waitForSnapshot(t, session, 5*time.Second, func(snapshot Snapshot) bool {
		return strings.Contains(snapshot.Preview, "LOCAL_READY") || gridContains(snapshot, "LOCAL_READY")
	})

	if err := session.WriteInput("exit\r\n"); err != nil {
		t.Fatalf("WriteInput(exit) error = %v", err)
	}
	waitForSnapshot(t, session, 3*time.Second, func(snapshot Snapshot) bool {
		return !snapshot.Running
	})
}

func mustLoadRuntime(t *testing.T) *Runtime {
	t.Helper()

	runtime, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return runtime
}

func mustCommandSession(t *testing.T, runtime *Runtime, args ...string) *Session {
	t.Helper()

	session, err := runtime.NewCommandSession(args)
	if err != nil {
		t.Fatalf("NewCommandSession(%q) error = %v", args, err)
	}
	return session
}

func waitForSnapshot(t *testing.T, session *Session, timeout time.Duration, ready func(Snapshot) bool) Snapshot {
	t.Helper()

	deadline := time.Now().Add(timeout)
	var last Snapshot
	for time.Now().Before(deadline) {
		snapshot, err := session.Snapshot()
		if err != nil {
			t.Fatalf("Snapshot() error = %v", err)
		}
		last = snapshot
		if ready(snapshot) {
			return snapshot
		}
		time.Sleep(waitStep)
	}
	t.Fatalf("condition was not met within %s; last snapshot: running=%t exit=%d preview=%q grid=%q", timeout, last.Running, last.ExitCode, last.Preview, last.GridLines)
	return Snapshot{}
}

func gridContains(snapshot Snapshot, needle string) bool {
	for _, line := range snapshot.GridLines {
		if strings.Contains(line, needle) {
			return true
		}
	}
	return false
}

func gridContainsFold(snapshot Snapshot, needle string) bool {
	needle = strings.ToLower(needle)
	for _, line := range snapshot.GridLines {
		if strings.Contains(strings.ToLower(line), needle) {
			return true
		}
	}
	return false
}

func containsStyledText(snapshot Snapshot, text string) bool {
	if len(text) == 0 || snapshot.CellCols == 0 {
		return false
	}
	width := int(snapshot.CellCols)
	want := []rune(text)
	for rowStart := 0; rowStart+width <= len(snapshot.Cells); rowStart += width {
		for col := 0; col+len(want) <= width; col++ {
			matches := true
			styled := false
			for offset, ch := range want {
				cell := snapshot.Cells[rowStart+col+offset]
				if cell.Char != ch {
					matches = false
					break
				}
				if cell.FG != 0xffffffff || cell.BG != 0xffffffff || cell.Attributes != 0 {
					styled = true
				}
			}
			if matches && styled {
				return true
			}
		}
	}
	return false
}
