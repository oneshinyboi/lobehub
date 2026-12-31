package sessiontest

import (
	"encoding/json"
	"fmt"
	"io"
)

// ChatToolCall is one chunk of a LobeHub chat stream's `tool_calls` event:
// an element of the event's data array (StreamToolCallChunkData) — the
// chunk's type ("function" when empty), the call's index, its id and the
// piece of the function name or arguments it carries. Empty Id, Name and
// Arguments are left out of the element.
type ChatToolCall struct {
	Type      string
	Index     int
	Id        string
	Name      string
	Arguments string
}

// element returns the JSON object of the chunk as StreamToolCallChunkData
// carries it: type, numeric index, the id when set, and function with the
// name and argument piece that are set.
func (c ChatToolCall) element() map[string]any {
	typ := c.Type
	if typ == "" {
		typ = "function"
	}
	fn := map[string]any{}
	if c.Name != "" {
		fn["name"] = c.Name
	}
	if c.Arguments != "" {
		fn["arguments"] = c.Arguments
	}
	el := map[string]any{"type": typ, "index": c.Index, "function": fn}
	if c.Id != "" {
		el["id"] = c.Id
	}
	return el
}

// SetLobeChatToolCalls sets the tool call chunks the LobeHub chat route
// streams: each ChatToolCall is sent as one `tool_calls` event whose data
// is a one-element array — the StreamToolCallChunkData object — in order,
// after the reply's deltas and before its stats and stop events. It makes
// the chat route stream LobeHub's own SSE protocol; the configured deltas
// and stats stay as they are.
func (s *Server) SetLobeChatToolCalls(calls ...ChatToolCall) {
	s.mu.Lock()
	s.chatToolCalls = append([]ChatToolCall(nil), calls...)
	s.chatShape = chatShapeLobe
	s.chatStatus, s.chatErrorBody, s.chatStreamError = 0, "", ""
	s.mu.Unlock()
}

// HoldChatAfterToolCalls makes the LobeHub chat route write its configured
// deltas and the first n tool_calls events and then wait until ReleaseChat
// before the rest of the stream (the remaining tool calls, the stats events
// and the stop or error event), so a test can see the cards mid-stream.
func (s *Server) HoldChatAfterToolCalls(n int) {
	s.mu.Lock()
	s.chatGate = make(chan struct{})
	s.chatHoldBefore = false
	s.chatHoldAfterStats = false
	s.chatHoldAfterToolCalls = n
	s.mu.Unlock()
}

// writeToolCallEvent writes one LobeHub `tool_calls` event whose data is a
// one-element array holding the chunk: the shape the server's sse encoder
// gives a StreamProtocolToolCallChunk.
func writeToolCallEvent(w io.Writer, call ChatToolCall) {
	payload, _ := json.Marshal([]any{call.element()})
	_, _ = fmt.Fprintf(w, "id: chat-1\nevent: tool_calls\ndata: %s\n\n", payload)
}
