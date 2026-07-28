package termcore

import "fmt"

// nilHandleError builds the error returned when the Rust core fails to create a
// session and hands back a null handle. When the core recorded a bootstrap
// failure detail (see gort_last_error_message), it is appended so callers learn
// which Win32 stage failed rather than just "nil handle".
func nilHandleError(kind, detail string) error {
	if detail == "" {
		return fmt.Errorf("rust core returned nil %s handle", kind)
	}
	return fmt.Errorf("rust core returned nil %s handle: %s", kind, detail)
}
