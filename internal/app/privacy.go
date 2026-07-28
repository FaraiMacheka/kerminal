package app

import (
	"os"
	"regexp"
	"strings"
)

const diagnosticFramesEnv = "KERMINAL_WRITE_DIAGNOSTIC_FRAMES"

var (
	emailPattern       = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	windowsPathPattern = regexp.MustCompile(`[A-Za-z]:\\[^\s"']+`)
	sshTargetPattern   = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\b`)
)

func sanitizeDiagnosticText(text string) string {
	text = emailPattern.ReplaceAllString(text, "[redacted-email]")
	text = sshTargetPattern.ReplaceAllString(text, "[redacted-ssh-target]")
	text = windowsPathPattern.ReplaceAllString(text, "[redacted-path]")
	return text
}

func redactArgs(args []string) []string {
	redacted := make([]string, 0, len(args))
	redactNext := false
	for _, arg := range args {
		if redactNext {
			redacted = append(redacted, "[redacted]")
			redactNext = false
			continue
		}
		name, _, hasValue := strings.Cut(arg, "=")
		switch name {
		case "--ssh", "-ssh", "--host", "-host", "--user", "-user", "--identity", "-identity", "--extra-args", "-extra-args", "--connect", "-connect", "--path", "-path":
			if hasValue {
				redacted = append(redacted, name+"=[redacted]")
			} else {
				redacted = append(redacted, arg)
				redactNext = true
			}
		default:
			redacted = append(redacted, sanitizeDiagnosticText(arg))
		}
	}
	return redacted
}

func shouldWriteDiagnosticFrames() bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(diagnosticFramesEnv)))
	return value == "1" || value == "true" || value == "yes"
}
