package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPathsUseUserDataOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(userDataEnv, dir)

	paths, err := defaultPaths()
	if err != nil {
		t.Fatalf("defaultPaths() error = %v", err)
	}
	if paths.UserDataDir != dir {
		t.Fatalf("UserDataDir = %q, want %q", paths.UserDataDir, dir)
	}
	if paths.ConfigPath != filepath.Join(dir, "config.json") {
		t.Fatalf("ConfigPath = %q", paths.ConfigPath)
	}
	if paths.OutputDir != filepath.Join("build", "debug") {
		t.Fatalf("OutputDir = %q", paths.OutputDir)
	}
}

func TestMigrateLegacyUserDataCopiesMissingFiles(t *testing.T) {
	work := t.TempDir()
	paths := appPaths{
		OutputDir:    filepath.Join(work, "build", "debug"),
		UserDataDir:  filepath.Join(work, "user-data"),
		ConfigPath:   filepath.Join(work, "user-data", "config.json"),
		SessionsPath: filepath.Join(work, "user-data", "sessions.json"),
	}
	if err := os.MkdirAll(paths.OutputDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(paths.OutputDir, "config.json"), []byte(`{"theme":"amber"}`+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(config) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(paths.OutputDir, "sessions.json"), []byte("[]\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(sessions) error = %v", err)
	}

	if err := migrateLegacyUserData(paths); err != nil {
		t.Fatalf("migrateLegacyUserData() error = %v", err)
	}
	if _, err := os.Stat(paths.ConfigPath); err != nil {
		t.Fatalf("migrated config stat error = %v", err)
	}
	if _, err := os.Stat(paths.SessionsPath); err != nil {
		t.Fatalf("migrated sessions stat error = %v", err)
	}
}
