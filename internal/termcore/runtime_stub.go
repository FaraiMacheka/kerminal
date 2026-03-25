//go:build !windows || !cgo

package termcore

import "fmt"

type Runtime struct{}

type Session struct{}

func Load() (*Runtime, error) {
	return nil, fmt.Errorf("termcore cgo bridge is unavailable on this platform or build")
}

func (r *Runtime) Available() bool {
	return false
}

func (r *Runtime) Version() uint32 {
	return 0
}

func (r *Runtime) NewSession() (*Session, error) {
	return nil, fmt.Errorf("termcore unavailable")
}

func (r *Runtime) Close() error {
	return nil
}

func (s *Session) Close() error {
	return nil
}
