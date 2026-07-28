package session

import "fmt"

type ErrNotFound struct {
	Name string
}

func (e ErrNotFound) Error() string {
	if e.Name == "" {
		return "session not found"
	}
	return fmt.Sprintf("session %q not found", e.Name)
}
