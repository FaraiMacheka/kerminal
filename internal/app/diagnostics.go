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
	reportDir := filepath.Join("build", "debug", "reports")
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
	body.WriteString(fmt.Sprintf("args: %s\n", strings.Join(args, " ")))
	if err != nil {
		body.WriteString(fmt.Sprintf("error: %v\n", err))
	}
	if panicValue != nil {
		body.WriteString(fmt.Sprintf("panic: %v\n", panicValue))
	}
	body.WriteString("\nstack:\n")
	body.Write(debug.Stack())

	if writeErr := os.WriteFile(path, []byte(body.String()), 0o644); writeErr != nil {
		return "", fmt.Errorf("write report: %w", writeErr)
	}
	return path, nil
}
