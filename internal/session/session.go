package session

import "fmt"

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
	if s.Name == "" {
		return fmt.Errorf("session name is required")
	}
	if s.Type != TypeLocal && s.Type != TypeSSH {
		return fmt.Errorf("unsupported session type %q", s.Type)
	}
	if s.Type == TypeSSH && s.Host == "" {
		return fmt.Errorf("ssh session host is required")
	}
	return nil
}
