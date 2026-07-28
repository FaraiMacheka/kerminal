package app

import (
	"path/filepath"
	"testing"

	"gorustterm/internal/session"
)

func TestExportImportSessions(t *testing.T) {
	userData := filepath.Join(t.TempDir(), "user-data")
	t.Setenv(userDataEnv, userData)

	store, err := openDefaultStore()
	if err != nil {
		t.Fatalf("openDefaultStore() error = %v", err)
	}
	if err := store.Save(session.Session{Name: "prod", Type: session.TypeSSH, Host: "example.com", User: "alice"}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	exportPath := filepath.Join(t.TempDir(), "sessions-export.json")
	if err := ExportSessions(exportPath); err != nil {
		t.Fatalf("ExportSessions() error = %v", err)
	}

	importedUserData := filepath.Join(t.TempDir(), "imported-user-data")
	t.Setenv(userDataEnv, importedUserData)
	count, err := ImportSessions(exportPath)
	if err != nil {
		t.Fatalf("ImportSessions() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("ImportSessions() count = %d, want 1", count)
	}

	imported, err := openDefaultStore()
	if err != nil {
		t.Fatalf("openDefaultStore(imported) error = %v", err)
	}
	sessions := imported.List()
	if len(sessions) != 1 || sessions[0].Name != "prod" {
		t.Fatalf("imported sessions = %#v", sessions)
	}
}
