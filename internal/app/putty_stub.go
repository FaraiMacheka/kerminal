//go:build !windows

package app

import (
	"fmt"

	"gorustterm/internal/session"
)

func importPuTTYSessions(store session.Store) (puttyImportResult, error) {
	_ = store
	return puttyImportResult{}, fmt.Errorf("PuTTY import is currently supported only on Windows")
}
