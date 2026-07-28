package app

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type bugReportManifest struct {
	Time     string   `json:"time"`
	Version  string   `json:"version"`
	Includes []string `json:"includes"`
	Excludes []string `json:"excludes"`
}

func WriteBugReportBundle(path string) error {
	if path == "" {
		return fmt.Errorf("bug report bundle path is required")
	}
	paths, err := defaultPaths()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create bug report directory: %w", err)
	}

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create bug report bundle: %w", err)
	}
	defer file.Close()

	archive := zip.NewWriter(file)
	defer archive.Close()

	manifest := bugReportManifest{
		Time:    time.Now().Format(time.RFC3339),
		Version: appVersion,
		Includes: []string{
			"manifest.json",
			"runtime-check.json when present",
			"redacted crash/error reports when present",
		},
		Excludes: []string{
			"last-frame.ansi",
			"config.json",
			"sessions.json",
			"terminal output",
			"clipboard contents",
			"private keys",
		},
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode bug report manifest: %w", err)
	}
	if err := addZipFile(archive, "manifest.json", data); err != nil {
		return err
	}

	runtimeReport := filepath.Join(paths.OutputDir, "runtime-check.json")
	if data, err := os.ReadFile(runtimeReport); err == nil {
		if err := addZipFile(archive, "runtime-check.json", data); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read runtime report: %w", err)
	}

	reportFiles, err := filepath.Glob(filepath.Join(paths.CrashReportDir, "*.log"))
	if err != nil {
		return fmt.Errorf("list diagnostic reports: %w", err)
	}
	for _, reportFile := range reportFiles {
		data, err := os.ReadFile(reportFile)
		if err != nil {
			return fmt.Errorf("read diagnostic report: %w", err)
		}
		name := filepath.Base(reportFile)
		if err := addZipFile(archive, filepath.Join("reports", name), []byte(sanitizeDiagnosticText(string(data)))); err != nil {
			return err
		}
	}
	return nil
}

func addZipFile(archive *zip.Writer, name string, data []byte) error {
	writer, err := archive.Create(filepath.ToSlash(name))
	if err != nil {
		return fmt.Errorf("create bundle entry %s: %w", name, err)
	}
	if _, err := writer.Write(data); err != nil {
		return fmt.Errorf("write bundle entry %s: %w", name, err)
	}
	return nil
}
