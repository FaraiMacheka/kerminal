package app

import (
	"fmt"

	"gorustterm/internal/config"
	"gorustterm/internal/session"
	"gorustterm/internal/ssh"
	"gorustterm/internal/termcore"
)

// Run wires together the initial application layers.
func Run() error {
	cfg := config.Default()
	store := session.NewMemoryStore()

	sess := session.Session{
		Name: "Local Shell",
		Type: session.TypeLocal,
	}

	if err := store.Save(sess); err != nil {
		return fmt.Errorf("save default session: %w", err)
	}

	runtime, err := termcore.Load()
	if err != nil {
		return fmt.Errorf("load rust core: %w", err)
	}
	defer runtime.Close()

	termSession, err := runtime.NewSession()
	if err != nil {
		return fmt.Errorf("create rust session: %w", err)
	}
	defer termSession.Close()

	if err := termSession.Resize(40, 120); err != nil {
		return fmt.Errorf("resize rust session: %w", err)
	}

	snapshot, err := termSession.Snapshot()
	if err != nil {
		return fmt.Errorf("snapshot rust session: %w", err)
	}

	_, _ = ssh.Builder{
		DefaultPort: cfg.SSH.DefaultPort,
	}.Build(session.Session{
		Name: "Example SSH",
		Type: session.TypeSSH,
		Host: "example.com",
		User: "user",
	})

	fmt.Printf(
		"GoRustTerm scaffold initialized with rust core v%d (%dx%d, cursor=%d,%d visible=%t)\n",
		runtime.Version(),
		snapshot.Cols,
		snapshot.Rows,
		snapshot.CursorCol,
		snapshot.CursorRow,
		snapshot.CursorVisible,
	)
	return nil
}
