package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const appVersion = "0.2.0"

type startupState struct {
	LastSeenVersion string `json:"last_seen_version"`
}

func maybeShowStartupBanner(outputDir string, out io.Writer) error {
	statePath := filepath.Join(outputDir, "app-state.json")

	state, err := loadStartupState(statePath)
	if err != nil {
		return err
	}

	show := state.LastSeenVersion == "" || state.LastSeenVersion != appVersion
	if show {
		writeStartupBanner(out, state.LastSeenVersion)
		time.Sleep(900 * time.Millisecond)
	}

	state.LastSeenVersion = appVersion
	return saveStartupState(statePath, state)
}

func loadStartupState(path string) (startupState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return startupState{}, nil
		}
		return startupState{}, fmt.Errorf("read startup state: %w", err)
	}
	if len(data) == 0 {
		return startupState{}, nil
	}

	var state startupState
	if err := json.Unmarshal(data, &state); err != nil {
		return startupState{}, fmt.Errorf("decode startup state: %w", err)
	}
	return state, nil
}

func saveStartupState(path string, state startupState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create startup state directory: %w", err)
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode startup state: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write startup state: %w", err)
	}
	return nil
}

func writeStartupBanner(out io.Writer, previousVersion string) {
	message := "First launch"
	if previousVersion != "" {
		message = fmt.Sprintf("Updated from %s", previousVersion)
	}

	fmt.Fprintln(out, "")
	fmt.Fprintln(out, " _                                         _ ")
	fmt.Fprintln(out, "| | _____ _ __ _ __ ___ (_)_ __   __ _| |")
	fmt.Fprintln(out, "| |/ / _ \\ '__| '_ ` _ \\| | '_ \\ / _` | |")
	fmt.Fprintln(out, "|   <  __/ |  | | | | | | | | | | (_| | |")
	fmt.Fprintln(out, "|_|\\_\\___|_|  |_| |_| |_|_|_| |_|\\__,_|_|")
	fmt.Fprintf(out, "kerminal %s  %s\n\n", appVersion, message)
}
