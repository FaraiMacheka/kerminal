package app

import (
	"bytes"
	"testing"
)

func TestLiveInputRouterRecognizesScrollShortcuts(t *testing.T) {
	var router liveInputRouter

	actions := router.Feed([]byte("\x1b[5;2~\x1b[6;2~"))
	if len(actions) != 2 {
		t.Fatalf("Feed() action count = %d, want 2", len(actions))
	}
	if actions[0].ScrollDelta != 1 {
		t.Fatalf("scroll up delta = %d, want 1", actions[0].ScrollDelta)
	}
	if actions[1].ScrollDelta != -1 {
		t.Fatalf("scroll down delta = %d, want -1", actions[1].ScrollDelta)
	}
}

func TestLiveInputRouterBuffersPartialSequences(t *testing.T) {
	var router liveInputRouter

	actions := router.Feed([]byte("\x1b[5;"))
	if len(actions) != 0 {
		t.Fatalf("Feed(partial) actions = %d, want 0", len(actions))
	}

	actions = router.Feed([]byte("2~x"))
	if len(actions) != 2 {
		t.Fatalf("Feed(completed) action count = %d, want 2", len(actions))
	}
	if actions[0].ScrollDelta != 1 {
		t.Fatalf("scroll up delta = %d, want 1", actions[0].ScrollDelta)
	}
	if !bytes.Equal(actions[1].Write, []byte("x")) {
		t.Fatalf("write payload = %#v, want %#v", actions[1].Write, []byte("x"))
	}
}

func TestLiveInputRouterRecognizesExit(t *testing.T) {
	var router liveInputRouter

	actions := router.Feed([]byte{0x03})
	if len(actions) != 1 || !actions[0].Exit {
		t.Fatalf("Feed(ctrl-c) = %#v, want exit action", actions)
	}
}
