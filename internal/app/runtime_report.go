package app

import (
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "time"
)

type runtimeReport struct {
    Time              string `json:"time"`
    Version           string `json:"version"`
    RustCoreVersion   uint32 `json:"rust_core_version"`
    RuntimeAvailable  bool   `json:"runtime_available"`
    UsedCommandProbe  bool   `json:"used_command_probe"`
    Verification      string `json:"verification"`
    Theme             string `json:"theme"`
    FontFace          string `json:"font_face"`
    SessionCount      int    `json:"session_count"`
    SnapshotRows      uint16 `json:"snapshot_rows"`
    SnapshotCols      uint16 `json:"snapshot_cols"`
    RenderRows        uint16 `json:"render_rows"`
    RenderCols        uint16 `json:"render_cols"`
}

func writeRuntimeReport(outputDir string, report runtimeReport) error {
    if err := os.MkdirAll(outputDir, 0o755); err != nil {
        return fmt.Errorf("create runtime report directory: %w", err)
    }
    data, err := json.MarshalIndent(report, "", "  ")
    if err != nil {
        return fmt.Errorf("encode runtime report: %w", err)
    }
    data = append(data, '\n')
    path := filepath.Join(outputDir, "runtime-check.json")
    if err := os.WriteFile(path, data, 0o644); err != nil {
        return fmt.Errorf("write runtime report: %w", err)
    }
    return nil
}

func newRuntimeReport(rustVersion uint32, runtimeAvailable, usedCommandProbe bool, verification, theme, fontFace string, sessionCount int, snapshotRows, snapshotCols, renderRows, renderCols uint16) runtimeReport {
    return runtimeReport{
        Time:             time.Now().Format(time.RFC3339),
        Version:          appVersion,
        RustCoreVersion:  rustVersion,
        RuntimeAvailable: runtimeAvailable,
        UsedCommandProbe: usedCommandProbe,
        Verification:     verification,
        Theme:            theme,
        FontFace:         fontFace,
        SessionCount:     sessionCount,
        SnapshotRows:     snapshotRows,
        SnapshotCols:     snapshotCols,
        RenderRows:       renderRows,
        RenderCols:       renderCols,
    }
}
