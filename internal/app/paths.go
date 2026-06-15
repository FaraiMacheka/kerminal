package app

import (
    "path/filepath"

    "gorustterm/internal/config"
)

func outputDir() string {
    return filepath.Join("build", "debug")
}

func openDefaultConfig() (config.Config, error) {
    return config.LoadOrCreate(filepath.Join(outputDir(), "config.json"))
}
