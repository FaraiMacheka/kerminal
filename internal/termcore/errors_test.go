package termcore

import (
	"strings"
	"testing"
)

func TestNilHandleErrorWithoutDetail(t *testing.T) {
	err := nilHandleError("session", "")
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := err.Error(); got != "rust core returned nil session handle" {
		t.Fatalf("unexpected message: %q", got)
	}
}

func TestNilHandleErrorWithDetail(t *testing.T) {
	err := nilHandleError("command session", "CreateProcessW failed (os error 2)")
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "command session") {
		t.Fatalf("expected the session kind in %q", msg)
	}
	if !strings.Contains(msg, "CreateProcessW failed (os error 2)") {
		t.Fatalf("expected the bootstrap detail in %q", msg)
	}
}
