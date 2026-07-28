package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteCrashReportUsesUserDataAndRedactsSensitiveArgs(t *testing.T) {
	userData := t.TempDir()
	t.Setenv(userDataEnv, userData)

	path, err := WriteCrashReport("error", nil, []string{"kerminal.exe", "--live", "--ssh", "prod.example.com", "--user=alice", "--identity", "C:\\keys\\prod.pem"}, nil)
	if err != nil {
		t.Fatalf("WriteCrashReport() error = %v", err)
	}
	if filepath.Dir(path) != filepath.Join(userData, "reports") {
		t.Fatalf("report dir = %q, want reports under user data", filepath.Dir(path))
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	body := string(data)
	for _, secret := range []string{"prod.example.com", "alice", "prod.pem"} {
		if strings.Contains(body, secret) {
			t.Fatalf("report contains unredacted secret %q:\n%s", secret, body)
		}
	}
}

func TestWriteCrashReportRedactsErrorAndPanicText(t *testing.T) {
	userData := t.TempDir()
	t.Setenv(userDataEnv, userData)

	path, err := WriteCrashReport("panic", fmt.Errorf("failed connecting alice@prod.example.com with C:\\keys\\prod.pem"), []string{"kerminal.exe", "--save-session", "--host", "prod.example.com", "--user", "alice"}, "panic for bob@example.com at C:\\secret\\file.txt")
	if err != nil {
		t.Fatalf("WriteCrashReport() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	body := string(data)
	for _, secret := range []string{"alice@prod.example.com", "prod.example.com", "bob@example.com", "C:\\keys\\prod.pem", "C:\\secret\\file.txt"} {
		if strings.Contains(body, secret) {
			t.Fatalf("report contains unredacted secret %q:\n%s", secret, body)
		}
	}
}
