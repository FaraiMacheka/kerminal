package app

import (
	"fmt"
	"os"
	"path/filepath"

	"gorustterm/internal/config"
)

const userDataEnv = "KERMINAL_USER_DATA_DIR"

type appPaths struct {
	OutputDir      string
	UserDataDir    string
	ConfigPath     string
	SessionsPath   string
	AppStatePath   string
	CrashReportDir string
}

func outputDir() string {
	return filepath.Join("build", "debug")
}

func defaultPaths() (appPaths, error) {
	userDir, err := userDataDir()
	if err != nil {
		return appPaths{}, err
	}
	outDir := outputDir()
	return appPaths{
		OutputDir:      outDir,
		UserDataDir:    userDir,
		ConfigPath:     filepath.Join(userDir, "config.json"),
		SessionsPath:   filepath.Join(userDir, "sessions.json"),
		AppStatePath:   filepath.Join(userDir, "app-state.json"),
		CrashReportDir: filepath.Join(userDir, "reports"),
	}, nil
}

func userDataDir() (string, error) {
	if override := os.Getenv(userDataEnv); override != "" {
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Join(base, "Kerminal"), nil
}

func openDefaultConfig() (config.Config, error) {
	paths, err := defaultPaths()
	if err != nil {
		return config.Config{}, err
	}
	if err := migrateLegacyUserData(paths); err != nil {
		return config.Config{}, err
	}
	return config.LoadOrCreate(paths.ConfigPath)
}

func migrateLegacyUserData(paths appPaths) error {
	migrations := []struct {
		legacy string
		target string
	}{
		{filepath.Join(paths.OutputDir, "config.json"), paths.ConfigPath},
		{filepath.Join(paths.OutputDir, "sessions.json"), paths.SessionsPath},
	}

	for _, migration := range migrations {
		if err := copyFileIfTargetMissing(migration.legacy, migration.target); err != nil {
			return err
		}
	}
	return nil
}

func copyFileIfTargetMissing(source, target string) error {
	if _, err := os.Stat(target); err == nil {
		return nil
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("stat target %s: %w", target, err)
	}

	data, err := os.ReadFile(source)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read legacy file %s: %w", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create user data directory: %w", err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("migrate legacy file to %s: %w", target, err)
	}
	return nil
}
