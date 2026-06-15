package session

import "testing"

func TestSessionValidateRejectsWhitespaceName(t *testing.T) {
	err := Session{Name: "   ", Type: TypeLocal}.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want missing name failure")
	}
}

func TestSessionValidateRejectsInvalidSSHPort(t *testing.T) {
	err := Session{
		Name: "prod",
		Type: TypeSSH,
		Host: "example.com",
		Port: 70000,
	}.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want invalid port failure")
	}
}
