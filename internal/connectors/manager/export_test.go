package manager

// Entries returns how many entries the sign-ins hold.
func (s *SignIns) Entries() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.waits)
}
