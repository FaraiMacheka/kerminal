package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaybeShowStartupBannerOnFirstRun(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "app-state.json")
	var out bytes.Buffer

	if err := maybeShowStartupBanner(statePath, &out); err != nil {
		t.Fatalf("maybeShowStartupBanner() error = %v", err)
	}
	if !strings.Contains(out.String(), "First launch") {
		t.Fatalf("banner output = %q, want first launch text", out.String())
	}

	state, err := loadStartupState(statePath)
	if err != nil {
		t.Fatalf("loadStartupState() error = %v", err)
	}
	if state.LastSeenVersion != appVersion {
		t.Fatalf("LastSeenVersion = %q, want %q", state.LastSeenVersion, appVersion)
	}
}

func TestMaybeShowStartupBannerSkipsRepeatedRun(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "app-state.json")
	if err := saveStartupState(statePath, startupState{LastSeenVersion: appVersion}); err != nil {
		t.Fatalf("saveStartupState() error = %v", err)
	}

	var out bytes.Buffer
	if err := maybeShowStartupBanner(statePath, &out); err != nil {
		t.Fatalf("maybeShowStartupBanner() error = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("banner output = %q, want no output", out.String())
	}
}
