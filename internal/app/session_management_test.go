package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveListDeleteAndValidateSessions(t *testing.T) {
	t.Setenv(userDataEnv, filepath.Join(t.TempDir(), "user-data"))

	if err := SaveSession(SaveSessionOptions{
		Name:      "Prod SSH",
		Host:      "example.com",
		User:      "alice",
		Port:      2222,
		Identity:  "C:/keys/id_ed25519",
		ExtraArgs: "-o StrictHostKeyChecking=no",
	}); err != nil {
		t.Fatalf("SaveSession() error = %v", err)
	}
	if err := SaveSession(SaveSessionOptions{
		Name: "prod ssh",
		Host: "example.org",
		User: "bob",
	}); err != nil {
		t.Fatalf("SaveSession(update) error = %v", err)
	}

	var list bytes.Buffer
	if err := ListSessions(&list); err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}
	if !strings.Contains(list.String(), "prod ssh (bob@example.org)") {
		t.Fatalf("ListSessions() = %q, want updated session", list.String())
	}

	var validation bytes.Buffer
	if err := ValidateSessions(&validation); err != nil {
		t.Fatalf("ValidateSessions() error = %v; output=%q", err, validation.String())
	}
	if !strings.Contains(validation.String(), "ok: prod ssh") {
		t.Fatalf("ValidateSessions() output = %q", validation.String())
	}

	if err := DeleteSession("PROD SSH"); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}
	list.Reset()
	if err := ListSessions(&list); err != nil {
		t.Fatalf("ListSessions(after delete) error = %v", err)
	}
	if strings.Contains(strings.ToLower(list.String()), "prod ssh") {
		t.Fatalf("deleted session still listed: %q", list.String())
	}
}

func TestSaveSessionRejectsInvalidSSH(t *testing.T) {
	t.Setenv(userDataEnv, filepath.Join(t.TempDir(), "user-data"))

	err := SaveSession(SaveSessionOptions{Name: "Broken", Host: "", Port: 70000})
	if err == nil {
		t.Fatal("SaveSession() error = nil, want validation failure")
	}
}

func TestDeleteSessionRejectsLocalShell(t *testing.T) {
	t.Setenv(userDataEnv, filepath.Join(t.TempDir(), "user-data"))

	if err := DeleteSession("Local Shell"); err == nil {
		t.Fatal("DeleteSession(Local Shell) error = nil, want failure")
	}
}
