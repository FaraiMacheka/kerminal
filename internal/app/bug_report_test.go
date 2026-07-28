package app

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteBugReportBundleExcludesSensitiveFiles(t *testing.T) {
	root := t.TempDir()
	userData := filepath.Join(root, "user-data")
	t.Setenv(userDataEnv, userData)

	paths, err := defaultPaths()
	if err != nil {
		t.Fatalf("defaultPaths() error = %v", err)
	}
	if err := os.MkdirAll(paths.OutputDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(output) error = %v", err)
	}
	if err := os.MkdirAll(paths.CrashReportDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(reports) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(paths.OutputDir, "runtime-check.json"), []byte(`{"verification":"ok"}`), 0o644); err != nil {
		t.Fatalf("WriteFile(runtime) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(paths.OutputDir, "last-frame.ansi"), []byte("SECRET_TERMINAL_OUTPUT"), 0o644); err != nil {
		t.Fatalf("WriteFile(frame) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(paths.CrashReportDir, "error-test.log"), []byte("host alice@prod.example.com path C:\\keys\\prod.pem"), 0o644); err != nil {
		t.Fatalf("WriteFile(report) error = %v", err)
	}

	bundlePath := filepath.Join(root, "bug-report.zip")
	if err := WriteBugReportBundle(bundlePath); err != nil {
		t.Fatalf("WriteBugReportBundle() error = %v", err)
	}

	reader, err := zip.OpenReader(bundlePath)
	if err != nil {
		t.Fatalf("OpenReader() error = %v", err)
	}
	defer reader.Close()

	contents := map[string]string{}
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatalf("Open(%s) error = %v", file.Name, err)
		}
		data, err := io.ReadAll(handle)
		handle.Close()
		if err != nil {
			t.Fatalf("ReadAll(%s) error = %v", file.Name, err)
		}
		contents[file.Name] = string(data)
	}

	if _, ok := contents["last-frame.ansi"]; ok {
		t.Fatal("bundle included last-frame.ansi")
	}
	if _, ok := contents["runtime-check.json"]; !ok {
		t.Fatal("bundle missing runtime-check.json")
	}
	report := contents["reports/error-test.log"]
	for _, secret := range []string{"alice@prod.example.com", "prod.pem", "SECRET_TERMINAL_OUTPUT"} {
		if strings.Contains(report+contents["manifest.json"], secret) {
			t.Fatalf("bundle contains secret %q", secret)
		}
	}
}
