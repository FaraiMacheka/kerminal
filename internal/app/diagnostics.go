package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

func WriteCrashReport(kind string, err error, args []string, panicValue any) (string, error) {
	paths, pathErr := defaultPaths()
	if pathErr != nil {
		return "", pathErr
	}
	reportDir := paths.CrashReportDir
	if mkErr := os.MkdirAll(reportDir, 0o755); mkErr != nil {
		return "", fmt.Errorf("create report directory: %w", mkErr)
	}

	timestamp := time.Now().Format("20060102-150405")
	path := filepath.Join(reportDir, fmt.Sprintf("%s-%s.log", kind, timestamp))

	var body strings.Builder
	body.WriteString("kerminal diagnostic report\n")
	body.WriteString(fmt.Sprintf("time: %s\n", time.Now().Format(time.RFC3339)))
	body.WriteString(fmt.Sprintf("version: %s\n", appVersion))
	body.WriteString(fmt.Sprintf("kind: %s\n", kind))
	body.WriteString(fmt.Sprintf("args: %s\n", strings.Join(redactArgs(args), " ")))
	if err != nil {
		body.WriteString(fmt.Sprintf("error: %s\n", sanitizeDiagnosticText(err.Error())))
	}
	if panicValue != nil {
		body.WriteString(fmt.Sprintf("panic: %s\n", sanitizeDiagnosticText(fmt.Sprint(panicValue))))
	}
	body.WriteString("\nstack:\n")
	body.Write(debug.Stack())

	if writeErr := os.WriteFile(path, []byte(body.String()), 0o644); writeErr != nil {
		return "", fmt.Errorf("write report: %w", writeErr)
	}
	return path, nil
}
