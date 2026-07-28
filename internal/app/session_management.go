package app

import (
	"fmt"
	"io"
	"strings"

	"gorustterm/internal/config"
	"gorustterm/internal/session"
	"gorustterm/internal/ssh"
)

type SaveSessionOptions struct {
	Name      string
	Host      string
	User      string
	Port      int
	Identity  string
	ExtraArgs string
	Local     bool
}

func ListSessions(out io.Writer) error {
	store, err := openDefaultStore()
	if err != nil {
		return err
	}
	for _, item := range store.List() {
		fmt.Fprintln(out, sessionLabel(item))
	}
	return nil
}

func SaveSession(opts SaveSessionOptions) error {
	store, err := openDefaultStore()
	if err != nil {
		return err
	}

	definition := session.Session{
		Name:         strings.TrimSpace(opts.Name),
		Type:         session.TypeSSH,
		Host:         strings.TrimSpace(opts.Host),
		User:         strings.TrimSpace(opts.User),
		Port:         opts.Port,
		IdentityFile: strings.TrimSpace(opts.Identity),
		ExtraArgs:    strings.Fields(opts.ExtraArgs),
	}
	if opts.Local {
		definition.Type = session.TypeLocal
		definition.Host = ""
		definition.User = ""
		definition.Port = 0
		definition.IdentityFile = ""
		definition.ExtraArgs = nil
	}
	if err := validateSessionForLaunch(openConfigOrDefault(), definition); err != nil {
		return err
	}
	return store.Save(definition)
}

func DeleteSession(name string) error {
	store, err := openDefaultStore()
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(name), "Local Shell") {
		return fmt.Errorf("cannot delete required Local Shell session")
	}
	return store.Delete(name)
}

func ValidateSessions(out io.Writer) error {
	cfg := openConfigOrDefault()
	store, err := openDefaultStore()
	if err != nil {
		return err
	}

	var failed int
	for _, item := range store.List() {
		if err := validateSessionForLaunch(cfg, item); err != nil {
			failed++
			fmt.Fprintf(out, "invalid: %s: %v\n", item.Name, err)
			continue
		}
		fmt.Fprintf(out, "ok: %s\n", item.Name)
	}
	if failed > 0 {
		return fmt.Errorf("%d session(s) failed validation", failed)
	}
	return nil
}

func openConfigOrDefault() config.Config {
	cfg, err := openDefaultConfig()
	if err != nil {
		return config.Default()
	}
	return cfg
}

func validateSessionForLaunch(cfg config.Config, item session.Session) error {
	if err := item.Validate(); err != nil {
		return err
	}
	if item.Type == session.TypeSSH {
		_, err := ssh.Builder{DefaultPort: cfg.SSH.DefaultPort}.Build(item)
		return err
	}
	return nil
}
