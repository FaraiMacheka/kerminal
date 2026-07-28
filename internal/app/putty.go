package app

// puttyImportResult reports what a PuTTY import produced: how many sessions
// were saved, and the names of entries that were skipped because they were
// incomplete.
//
// This lives outside the platform-tagged files because both the Windows
// implementation and the non-Windows stub return it, and nothing about it is
// platform-specific.
type puttyImportResult struct {
	Imported int
	Skipped  []string
}
