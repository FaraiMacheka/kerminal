package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorustterm/internal/render"
	"gorustterm/internal/session"
	"gorustterm/internal/ssh"
	"gorustterm/internal/termcore"
)

// Run wires together the initial application layers.
func Run() error {
	paths, err := defaultPaths()
	if err != nil {
		return err
	}
	if err := migrateLegacyUserData(paths); err != nil {
		return err
	}
	cfg, err := openDefaultConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := maybeShowStartupBanner(paths.AppStatePath, os.Stdout); err != nil {
		return err
	}
	store, err := session.NewFileStore(paths.SessionsPath)
	if err != nil {
		return fmt.Errorf("create session store: %w", err)
	}

	localSessionDef := session.Session{Name: "Local Shell", Type: session.TypeLocal}
	if err := store.Save(localSessionDef); err != nil {
		return fmt.Errorf("save default session: %w", err)
	}

	sshCommand, err := ssh.Builder{DefaultPort: cfg.SSH.DefaultPort}.Build(session.Session{
		Name: "Example SSH",
		Type: session.TypeSSH,
		Host: "example.com",
		User: "user",
	})
	if err != nil {
		return fmt.Errorf("build ssh command: %w", err)
	}

	runtime, err := termcore.Load()
	if err != nil {
		return fmt.Errorf("load rust core: %w", err)
	}
	defer runtime.Close()

	framePath := filepath.Join(paths.OutputDir, "last-frame.ansi")
	if err := os.MkdirAll(paths.OutputDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	runtimeAvailable := true
	verificationNote := "interactive local-shell verification"
	localSnapshot := termcore.Snapshot{}
	frame := render.Frame{}

	localSession, localErr := runtime.NewSession()
	usedCommandProbe := false
	if localErr != nil {
		localSession, err = runtime.NewCommandSession([]string{"cmd.exe", "/c", "echo GORUSTTERM_READY"})
		if err != nil {
			runtimeAvailable = false
			verificationNote = localErr.Error()
			if writeErr := os.WriteFile(framePath, []byte("GORUSTTERM_UNAVAILABLE\n"), 0o644); writeErr != nil {
				return fmt.Errorf("write fallback frame: %w", writeErr)
			}
		} else {
			usedCommandProbe = true
			verificationNote = "command-session verification"
		}
	}

	if runtimeAvailable {
		defer localSession.Close()
		if err := localSession.Resize(40, 120); err != nil {
			runtimeAvailable = false
			verificationNote = err.Error()
		} else {
			if !usedCommandProbe {
				if err := localSession.WriteInput("echo GORUSTTERM_READY\r\n"); err != nil {
					runtimeAvailable = false
					verificationNote = err.Error()
				}
			}
			time.Sleep(300 * time.Millisecond)
		}
	}

	if runtimeAvailable {
		localSnapshot, err = localSession.Snapshot()
		if err != nil {
			runtimeAvailable = false
			verificationNote = err.Error()
		}
	}
	if runtimeAvailable {
		frame, err = render.ANSI(localSnapshot)
		if err != nil {
			runtimeAvailable = false
			verificationNote = err.Error()
		}
	}
	if runtimeAvailable && shouldWriteDiagnosticFrames() {
		if err := os.WriteFile(framePath, []byte(frame.ANSI), 0o644); err != nil {
			return fmt.Errorf("write rendered frame: %w", err)
		}
	} else if !runtimeAvailable {
		if writeErr := os.WriteFile(framePath, []byte("GORUSTTERM_UNAVAILABLE\n"), 0o644); writeErr != nil {
			return fmt.Errorf("write fallback frame: %w", writeErr)
		}
	} else if _, statErr := os.Stat(framePath); statErr == nil {
		if removeErr := os.Remove(framePath); removeErr != nil {
			return fmt.Errorf("remove diagnostic frame: %w", removeErr)
		}
	}

	report := newRuntimeReport(
		runtime.Version(),
		runtimeAvailable,
		usedCommandProbe,
		verificationNote,
		cfg.Theme,
		cfg.Font.Face,
		len(store.List()),
		localSnapshot.Rows,
		localSnapshot.Cols,
		frame.Rows,
		frame.Cols,
	)
	if err := writeRuntimeReport(paths.OutputDir, report); err != nil {
		return err
	}

	preview := strings.TrimSpace(localSnapshot.Preview)
	if preview != "" {
		preview = "[redacted; set KERMINAL_WRITE_DIAGNOSTIC_FRAMES=1 for local frame capture]"
	}
	lastLine := ""
	for i := len(frame.Lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(frame.Lines[i])
		if line != "" {
			lastLine = line
			break
		}
	}
	if lastLine != "" {
		lastLine = "[redacted]"
	}
	fmt.Printf(
		"GoRustTerm scaffold initialized with rust core v%d (%dx%d, running=%t, exit=%d, sessions=%d, grid=%dx%d, render_rows=%d, render_cols=%d, theme=%q, font=%q, runtime_available=%t, command_probe=%t, verification=%q, last_line=%q, preview=%q, ssh_cmd=%q)\n",
		runtime.Version(),
		localSnapshot.Cols,
		localSnapshot.Rows,
		localSnapshot.Running,
		localSnapshot.ExitCode,
		len(store.List()),
		localSnapshot.CellCols,
		localSnapshot.CellRows,
		frame.Rows,
		frame.Cols,
		cfg.Theme,
		cfg.Font.Face,
		runtimeAvailable,
		usedCommandProbe,
		verificationNote,
		lastLine,
		preview,
		strings.Join(redactArgs(sshCommand), " "),
	)
	return nil
}
