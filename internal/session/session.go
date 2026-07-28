package session

import (
	"fmt"
	"strings"
)

type Type string

const (
	TypeLocal Type = "local"
	TypeSSH   Type = "ssh"
)

type Session struct {
	Name         string
	Type         Type
	Host         string
	User         string
	Port         int
	IdentityFile string
	ExtraArgs    []string
}

func (s Session) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("session name is required")
	}
	if s.Type != TypeLocal && s.Type != TypeSSH {
		return fmt.Errorf("unsupported session type %q", s.Type)
	}
	if s.Type == TypeSSH {
		if strings.TrimSpace(s.Host) == "" {
			return fmt.Errorf("ssh session host is required")
		}
		if s.Port < 0 || s.Port > 65535 {
			return fmt.Errorf("ssh session port must be between 0 and 65535")
		}
	}
	return nil
}
