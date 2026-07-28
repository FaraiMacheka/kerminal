package app

import (
	"bufio"
	"strings"
	"testing"

	"gorustterm/internal/session"
)

func TestQuickConnectSessionBuildsExpectedDefinition(t *testing.T) {
	definition := quickConnectSession(LiveOptions{
		SSHHost:   "example.com",
		SSHUser:   "alice",
		SSHPort:   2222,
		Identity:  "C:/keys/id_ed25519",
		ExtraArgs: "-o StrictHostKeyChecking=no",
	})

	if definition.Name != "SSH alice@example.com" {
		t.Fatalf("Name = %q, want %q", definition.Name, "SSH alice@example.com")
	}
	if definition.Type != session.TypeSSH {
		t.Fatalf("Type = %q, want %q", definition.Type, session.TypeSSH)
	}
	if len(definition.ExtraArgs) != 2 {
		t.Fatalf("ExtraArgs len = %d, want 2", len(definition.ExtraArgs))
	}
}

func TestFindSessionByNameIsCaseInsensitive(t *testing.T) {
	found, ok := findSessionByName([]session.Session{
		{Name: "Prod SSH", Type: session.TypeSSH, Host: "example.com"},
	}, "prod ssh")
	if !ok {
		t.Fatal("findSessionByName() ok = false, want true")
	}
	if found.Host != "example.com" {
		t.Fatalf("Host = %q, want %q", found.Host, "example.com")
	}
}

func TestPromptForQuickConnectParsesAnswers(t *testing.T) {
	input := strings.NewReader("example.com\nalice\n2222\nC:/keys/id_ed25519\n-o StrictHostKeyChecking=no\nProd SSH\ny\n")

	definition, save, err := promptForQuickConnect(bufio.NewReader(input), &strings.Builder{})
	if err != nil {
		t.Fatalf("promptForQuickConnect() error = %v", err)
	}
	if !save {
		t.Fatal("save = false, want true")
	}
	if definition.Name != "Prod SSH" || definition.Port != 2222 {
		t.Fatalf("definition = %#v, want parsed ssh values", definition)
	}
}
