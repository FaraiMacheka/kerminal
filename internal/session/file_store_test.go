package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileStoreSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")

	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}

	if err := store.Save(Session{Name: "Local Shell", Type: TypeLocal}); err != nil {
		t.Fatalf("Save(local) error = %v", err)
	}
	if err := store.Save(Session{Name: "prod", Type: TypeSSH, Host: "example.com", User: "alice", Port: 22}); err != nil {
		t.Fatalf("Save(ssh) error = %v", err)
	}
	if err := store.Save(Session{Name: "prod", Type: TypeSSH, Host: "example.com", User: "bob", Port: 2222}); err != nil {
		t.Fatalf("Save(update) error = %v", err)
	}

	reloaded, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore(reload) error = %v", err)
	}

	sessions := reloaded.List()
	if len(sessions) != 2 {
		t.Fatalf("List() len = %d, want 2", len(sessions))
	}
	if sessions[1].User != "bob" {
		t.Fatalf("updated session user = %q, want %q", sessions[1].User, "bob")
	}
	if sessions[1].Port != 2222 {
		t.Fatalf("updated session port = %d, want 2222", sessions[1].Port)
	}
}

func TestFileStoreRejectsInvalidExistingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	if err := os.WriteFile(path, []byte("[{\"name\":\"broken\",\"type\":\"ssh\"}]\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := NewFileStore(path); err == nil {
		t.Fatal("NewFileStore() error = nil, want validation failure")
	}
}
