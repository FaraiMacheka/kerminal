package config

import (
	"path/filepath"
	"testing"
)

func TestLoadOrCreateWritesDefaultConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	cfg, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("LoadOrCreate() error = %v", err)
	}
	if cfg.Theme == "" {
		t.Fatal("Theme is empty, want default theme")
	}
	if cfg.Version != 1 {
		t.Fatalf("Version = %d, want 1", cfg.Version)
	}
	if cfg.Font.Face == "" {
		t.Fatal("Font.Face is empty, want default face")
	}
}

func TestLoadOrCreateAppliesDefaultsToPartialConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := write(path, Config{Theme: "amber"}); err != nil {
		t.Fatalf("write() error = %v", err)
	}

	cfg, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("LoadOrCreate() error = %v", err)
	}
	if cfg.Theme != "amber" {
		t.Fatalf("Theme = %q, want amber", cfg.Theme)
	}
	if cfg.SSH.DefaultPort != 22 {
		t.Fatalf("SSH.DefaultPort = %d, want 22", cfg.SSH.DefaultPort)
	}
	if cfg.Version != 1 {
		t.Fatalf("Version = %d, want 1", cfg.Version)
	}
}
