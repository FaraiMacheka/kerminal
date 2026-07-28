package app

import (
	"fmt"
	"reflect"
	"testing"
)

func TestScrollbackBufferRetainsAppendedHistory(t *testing.T) {
	buffer := newScrollbackBuffer(10)

	// The core reports scrolled-off lines directly; the buffer just keeps them.
	buffer.Append("one", "two")
	buffer.SetCurrent([]string{"three", "four", "five"}, 3)

	got := buffer.View(3, 2)
	want := []string{"one", "two", "three"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("View() = %#v, want %#v", got, want)
	}
}

func TestScrollbackBufferClampsToCapacity(t *testing.T) {
	buffer := newScrollbackBuffer(2)

	buffer.Append("a", "b", "c")
	buffer.SetCurrent([]string{"d"}, 1)

	// Capacity 2 keeps only the newest two history lines, plus the current row.
	got := buffer.Combined()
	want := []string{"b", "c", "d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Combined() = %#v, want %#v", got, want)
	}
}

func TestScrollbackBufferSetCurrentReplacesRatherThanAccumulates(t *testing.T) {
	buffer := newScrollbackBuffer(10)

	buffer.SetCurrent([]string{"a", "b"}, 2)
	buffer.SetCurrent([]string{"c", "d"}, 2)

	got := buffer.Combined()
	want := []string{"c", "d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Combined() = %#v, want %#v", got, want)
	}
}

// A burst larger than any single screen must survive intact. Under the old
// diff-inference this was exactly the case that lost lines.
func TestScrollbackBufferKeepsBurstsLargerThanTheScreen(t *testing.T) {
	buffer := newScrollbackBuffer(1000)

	burst := make([]string, 0, 500)
	for i := 0; i < 500; i++ {
		burst = append(burst, fmt.Sprintf("line%03d", i))
	}
	buffer.Append(burst...)
	buffer.SetCurrent([]string{"prompt>"}, 1)

	combined := buffer.Combined()
	if len(combined) != 501 {
		t.Fatalf("Combined() length = %d, want 501", len(combined))
	}
	for i := 0; i < 500; i++ {
		if want := fmt.Sprintf("line%03d", i); combined[i] != want {
			t.Fatalf("combined[%d] = %q, want %q", i, combined[i], want)
		}
	}
}
