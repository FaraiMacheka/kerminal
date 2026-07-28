package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type FileStore struct {
	path     string
	sessions []Session
}

func NewFileStore(path string) (*FileStore, error) {
	if path == "" {
		return nil, fmt.Errorf("session store path is required")
	}

	store := &FileStore{path: path}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *FileStore) Save(session Session) error {
	if err := session.Validate(); err != nil {
		return err
	}

	s.sessions = upsertSession(s.sessions, session)
	return s.flush()
}

func (s *FileStore) List() []Session {
	out := make([]Session, len(s.sessions))
	copy(out, s.sessions)
	return out
}

func (s *FileStore) Delete(name string) error {
	var removed bool
	s.sessions, removed = deleteSession(s.sessions, name)
	if !removed {
		return ErrNotFound{Name: name}
	}
	return s.flush()
}

func (s *FileStore) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.sessions = nil
			return nil
		}
		return fmt.Errorf("read session store: %w", err)
	}
	if len(data) == 0 {
		s.sessions = nil
		return nil
	}

	var sessions []Session
	if err := json.Unmarshal(data, &sessions); err != nil {
		return fmt.Errorf("decode session store: %w", err)
	}
	for _, session := range sessions {
		if err := session.Validate(); err != nil {
			return fmt.Errorf("invalid session store contents: %w", err)
		}
	}

	s.sessions = sessions
	return nil
}

func (s *FileStore) flush() error {
	dir := filepath.Dir(s.path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create session store directory: %w", err)
		}
	}

	data, err := json.MarshalIndent(s.sessions, "", "  ")
	if err != nil {
		return fmt.Errorf("encode session store: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return fmt.Errorf("write session store: %w", err)
	}
	return nil
}
