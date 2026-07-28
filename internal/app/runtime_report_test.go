package app

import (
    "os"
    "path/filepath"
    "testing"
)

func TestWriteRuntimeReport(t *testing.T) {
    dir := t.TempDir()
    report := newRuntimeReport(2, true, false, "ok", "ocean", "Consolas", 1, 24, 80, 24, 80)
    if err := writeRuntimeReport(dir, report); err != nil {
        t.Fatalf("writeRuntimeReport() error = %v", err)
    }
    if _, err := os.Stat(filepath.Join(dir, "runtime-check.json")); err != nil {
        t.Fatalf("runtime-check.json stat error = %v", err)
    }
}
