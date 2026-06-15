//go:build !windows

package app

import "fmt"

func RunLive(opts LiveOptions) error {
	_ = opts
	return fmt.Errorf("live mode is currently supported only on Windows")
}
