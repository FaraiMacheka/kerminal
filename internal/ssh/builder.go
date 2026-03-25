package ssh

import (
	"fmt"
	"strconv"

	"gorustterm/internal/session"
)

type Builder struct {
	DefaultPort int
}

func (b Builder) Build(s session.Session) ([]string, error) {
	if s.Type != session.TypeSSH {
		return nil, fmt.Errorf("cannot build ssh command for session type %q", s.Type)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}

	port := s.Port
	if port == 0 {
		port = b.DefaultPort
	}

	target := s.Host
	if s.User != "" {
		target = s.User + "@" + s.Host
	}

	args := []string{"ssh", target, "-p", strconv.Itoa(port)}
	if s.IdentityFile != "" {
		args = append(args, "-i", s.IdentityFile)
	}
	args = append(args, s.ExtraArgs...)
	return args, nil
}
