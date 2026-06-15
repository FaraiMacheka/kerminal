//go:build !windows

package app

import (
    "fmt"

    "gorustterm/internal/session"
)

func importPuTTYSessions(store session.Store) (int, error) {
    _ = store
    return 0, fmt.Errorf("PuTTY import is currently supported only on Windows")
}
