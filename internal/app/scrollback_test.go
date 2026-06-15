package app

import (
	"reflect"
	"testing"
)

func TestScrollbackBufferTracksScrolledOffRows(t *testing.T) {
	buffer := newScrollbackBuffer(10)

	buffer.Update([]string{"one", "two", "three"}, 3)
	buffer.Update([]string{"two", "three", "four"}, 3)
	buffer.Update([]string{"three", "four", "five"}, 3)

	got := buffer.View(3, 2)
	want := []string{"one", "two", "three"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("View() = %#v, want %#v", got, want)
	}
}

func TestScrollbackBufferClampsToCapacity(t *testing.T) {
	buffer := newScrollbackBuffer(2)

	buffer.Update([]string{"a", "b"}, 2)
	buffer.Update([]string{"b", "c"}, 2)
	buffer.Update([]string{"c", "d"}, 2)

	got := buffer.View(4, 0)
	want := []string{"a", "b", "c", "d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("View() = %#v, want %#v", got, want)
	}
}
