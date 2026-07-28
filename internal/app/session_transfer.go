package app

import (
	"fmt"

	"gorustterm/internal/session"
)

func ExportSessions(path string) error {
	if path == "" {
		return fmt.Errorf("export path is required")
	}
	store, err := openDefaultStore()
	if err != nil {
		return err
	}
	target, err := session.NewFileStore(path)
	if err != nil {
		return err
	}
	for _, item := range store.List() {
		if err := target.Save(item); err != nil {
			return fmt.Errorf("export session %q: %w", item.Name, err)
		}
	}
	return nil
}

func ImportSessions(path string) (int, error) {
	if path == "" {
		return 0, fmt.Errorf("import path is required")
	}
	source, err := session.NewFileStore(path)
	if err != nil {
		return 0, err
	}
	target, err := openDefaultStore()
	if err != nil {
		return 0, err
	}
	imported := 0
	for _, item := range source.List() {
		if err := target.Save(item); err != nil {
			return imported, fmt.Errorf("import session %q: %w", item.Name, err)
		}
		imported++
	}
	return imported, nil
}
