package session

import "strings"

type Store interface {
	Save(Session) error
	List() []Session
	Delete(name string) error
}

type MemoryStore struct {
	sessions []Session
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{}
}

func (s *MemoryStore) Save(session Session) error {
	if err := session.Validate(); err != nil {
		return err
	}
	s.sessions = upsertSession(s.sessions, session)
	return nil
}

func (s *MemoryStore) List() []Session {
	out := make([]Session, len(s.sessions))
	copy(out, s.sessions)
	return out
}

func (s *MemoryStore) Delete(name string) error {
	var removed bool
	s.sessions, removed = deleteSession(s.sessions, name)
	if !removed {
		return ErrNotFound{Name: name}
	}
	return nil
}

func upsertSession(sessions []Session, session Session) []Session {
	for i := range sessions {
		if strings.EqualFold(sessions[i].Name, session.Name) {
			sessions[i] = session
			return sessions
		}
	}
	return append(sessions, session)
}

func deleteSession(sessions []Session, name string) ([]Session, bool) {
	name = strings.TrimSpace(name)
	for i := range sessions {
		if strings.EqualFold(sessions[i].Name, name) {
			return append(sessions[:i], sessions[i+1:]...), true
		}
	}
	return sessions, false
}
