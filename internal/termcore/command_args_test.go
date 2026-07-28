package termcore

import (
	"bytes"
	"testing"
)

func TestEncodeCommandArgsFiltersEmptyValues(t *testing.T) {
	payload := encodeCommandArgs([]string{"powershell.exe", "", "-NoLogo"})

	want := []byte("powershell.exe\x00-NoLogo\x00")
	if !bytes.Equal(payload, want) {
		t.Fatalf("encodeCommandArgs() = %#v, want %#v", payload, want)
	}
}

func TestEncodeCommandArgsReturnsNilWhenNothingRemains(t *testing.T) {
	if payload := encodeCommandArgs([]string{"", ""}); payload != nil {
		t.Fatalf("encodeCommandArgs() = %#v, want nil", payload)
	}
}
