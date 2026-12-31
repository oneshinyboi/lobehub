package sessiontest

// ChatStats is the usage and speed a LobeHub chat stream reports in its
// `usage` (ModelUsage) and `speed` (ModelPerformance) events: Usage is the
// JSON object of the usage event and Speed the JSON object of the speed
// event. A nil field leaves that event out; an empty map sends an empty
// object.
type ChatStats struct {
	Usage map[string]any
	Speed map[string]any
}

// SetLobeChatStats sets the usage and speed objects the chat route reports
// in LobeHub's own SSE protocol. They are written as the `usage` and `speed`
// events after the reply's deltas and before its stop event, on every
// LobeHub stream until set again. The configured deltas and wire shape stay
// as they are.
func (s *Server) SetLobeChatStats(stats ChatStats) {
	s.mu.Lock()
	s.chatStats = ChatStats{Usage: cloneObject(stats.Usage), Speed: cloneObject(stats.Speed)}
	s.mu.Unlock()
}

// HoldChatAfterStats makes the LobeHub chat route write its configured
// stats events and then wait until ReleaseChat before its stop event, so a
// test can see the stats arrive while the reply still streams.
func (s *Server) HoldChatAfterStats() {
	s.mu.Lock()
	s.chatGate = make(chan struct{})
	s.chatHoldBefore = false
	s.chatHoldAfterStats = true
	s.chatHoldAfterToolCalls = 0
	s.mu.Unlock()
}

// cloneObject copies a JSON object map so a test's later edits do not race
// the chat handler.
func cloneObject(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
