package ssh

import (
	"reflect"
	"testing"

	"gorustterm/internal/session"
)

func TestBuilderBuild(t *testing.T) {
	args, err := Builder{DefaultPort: 22}.Build(session.Session{
		Name: "prod",
		Type: session.TypeSSH,
		Host: "example.com",
		User: "alice",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	want := []string{"ssh", "-p", "22", "alice@example.com"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("Build() = %#v, want %#v", args, want)
	}
}

func TestBuilderBuildWithIdentityAndExtraArgs(t *testing.T) {
	args, err := Builder{DefaultPort: 22}.Build(session.Session{
		Name:         "prod",
		Type:         session.TypeSSH,
		Host:         "example.com",
		User:         "alice",
		Port:         2222,
		IdentityFile: "C:/keys/id_ed25519",
		ExtraArgs:    []string{"-o", "StrictHostKeyChecking=no"},
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	want := []string{"ssh", "-p", "2222", "-i", "C:/keys/id_ed25519", "-o", "StrictHostKeyChecking=no", "alice@example.com"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("Build() = %#v, want %#v", args, want)
	}
}

func TestBuilderRejectsInvalidPort(t *testing.T) {
	_, err := Builder{DefaultPort: 0}.Build(session.Session{
		Name: "prod",
		Type: session.TypeSSH,
		Host: "example.com",
	})
	if err == nil {
		t.Fatal("Build() error = nil, want invalid port failure")
	}
}
