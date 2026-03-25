package session

type Store interface {
	Save(Session) error
	List() []Session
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
	s.sessions = append(s.sessions, session)
	return nil
}

func (s *MemoryStore) List() []Session {
	out := make([]Session, len(s.sessions))
	copy(out, s.sessions)
	return out
}
