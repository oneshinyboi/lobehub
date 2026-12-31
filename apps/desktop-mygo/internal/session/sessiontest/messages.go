package sessiontest

// HoldMessages makes message.getMessages wait to answer until
// ReleaseMessages is called, so a test can see a topic's messages loading.
func (s *Server) HoldMessages() {
	s.mu.Lock()
	s.messagesGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseMessages lets held message.getMessages answers through.
func (s *Server) ReleaseMessages() {
	s.mu.Lock()
	gate := s.messagesGate
	s.messagesGate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}
