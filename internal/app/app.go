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
    cfg, err := openDefaultConfig()
    if err != nil {
        return fmt.Errorf("load config: %w", err)
    }
    outDir := outputDir()
    if err := maybeShowStartupBanner(outDir, os.Stdout); err != nil {
        return err
    }
    storePath := filepath.Join(outDir, "sessions.json")
    store, err := session.NewFileStore(storePath)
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

    framePath := filepath.Join(outDir, "last-frame.ansi")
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
    if runtimeAvailable {
        if err := os.WriteFile(framePath, []byte(frame.ANSI), 0o644); err != nil {
            return fmt.Errorf("write rendered frame: %w", err)
        }
    } else if _, statErr := os.Stat(framePath); statErr != nil {
        if writeErr := os.WriteFile(framePath, []byte("GORUSTTERM_UNAVAILABLE\n"), 0o644); writeErr != nil {
            return fmt.Errorf("write fallback frame: %w", writeErr)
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
    if err := writeRuntimeReport(outDir, report); err != nil {
        return err
    }

    preview := strings.TrimSpace(localSnapshot.Preview)
    lastLine := ""
    for i := len(frame.Lines) - 1; i >= 0; i-- {
        line := strings.TrimSpace(frame.Lines[i])
        if line != "" {
            lastLine = line
            break
        }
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
        strings.Join(sshCommand, " "),
    )
    return nil
}
