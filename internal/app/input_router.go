package app

import "bytes"

var (
	scrollUpSequence   = []byte("\x1b[5;2~")
	scrollDownSequence = []byte("\x1b[6;2~")
)

type liveInputAction struct {
	Write       []byte
	ScrollDelta int
	Exit        bool
}

type liveInputRouter struct {
	pending []byte
}

func (r *liveInputRouter) Feed(chunk []byte) []liveInputAction {
	r.pending = append(r.pending, chunk...)
	var actions []liveInputAction

	for len(r.pending) > 0 {
		switch {
		case r.pending[0] == 0x03:
			actions = append(actions, liveInputAction{Exit: true})
			r.pending = r.pending[1:]
		case bytes.HasPrefix(r.pending, scrollUpSequence):
			actions = append(actions, liveInputAction{ScrollDelta: 1})
			r.pending = r.pending[len(scrollUpSequence):]
		case bytes.HasPrefix(r.pending, scrollDownSequence):
			actions = append(actions, liveInputAction{ScrollDelta: -1})
			r.pending = r.pending[len(scrollDownSequence):]
		case hasKnownPrefix(r.pending):
			return actions
		default:
			actions = append(actions, liveInputAction{Write: []byte{r.pending[0]}})
			r.pending = r.pending[1:]
		}
	}

	return actions
}

func hasKnownPrefix(buf []byte) bool {
	return bytes.HasPrefix(scrollUpSequence, buf) || bytes.HasPrefix(scrollDownSequence, buf)
}
