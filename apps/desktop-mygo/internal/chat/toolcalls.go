package chat

import (
	"encoding/json"
)

// ToolCall is one tool call an assistant reply streams, accumulated from
// the LobeHub stream's `tool_calls` events (StreamToolCallChunkData): the
// call's index in the event's array, its id when the server sent one, the
// function name of the tool it calls and the arguments string built from
// the chunks that carried pieces of it.
type ToolCall struct {
	// Index is the call's index in the stream's tool_calls array: the key
	// the chunks of one call accumulate under.
	Index int
	// Id is the call's id, when the stream sent one.
	Id string
	// Name is the name of the function the call calls; empty while no
	// chunk has carried it yet.
	Name string
	// Arguments is the arguments string accumulated from the call's
	// chunks, in the order they arrived.
	Arguments string
}

// toolCallChunk is one element of a `tool_calls` event's data array
// (StreamToolCallChunkData): the chunk's type, the call's index, its id and
// the piece of the function's name or arguments it carries.
type toolCallChunk struct {
	Type     string            `json:"type"`
	Index    *float64          `json:"index"`
	Id       string            `json:"id"`
	Function *toolCallFunction `json:"function"`
}

// toolCallFunction is the function part of a tool call chunk: the name of
// the tool (sent once, when the call is announced) and the next piece of
// its arguments string.
type toolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// toolCalls accumulates the tool calls a reply streams, one call per index,
// kept in the order the calls first appear in the stream.
type toolCalls struct {
	calls []ToolCall
}

// apply folds the data of a `tool_calls` event — a JSON array of
// StreamToolCallChunkData objects — into the calls: each element with a
// numeric index and the type "function" finds the call for that index, or
// creates it at the end (its first appearance), sets its name when the
// element carries a non-empty one, and appends function.arguments to its
// arguments. An element without a numeric index or of another type is
// ignored, as is a payload that is not a JSON array and an element that is
// not a valid chunk; none of them fails the stream. It reports whether any
// call changed.
func (t *toolCalls) apply(payload string) bool {
	var elements []json.RawMessage
	if err := json.Unmarshal([]byte(payload), &elements); err != nil {
		return false
	}
	changed := false
	for _, element := range elements {
		var chunk toolCallChunk
		if err := json.Unmarshal(element, &chunk); err != nil {
			continue
		}
		if chunk.Type != "function" || chunk.Index == nil {
			continue
		}
		index := int(*chunk.Index)
		at := t.find(index)
		if at < 0 {
			t.calls = append(t.calls, ToolCall{Index: index})
			at = len(t.calls) - 1
			changed = true
		}
		call := &t.calls[at]
		if chunk.Id != "" && call.Id != chunk.Id {
			call.Id = chunk.Id
			changed = true
		}
		if chunk.Function != nil {
			if chunk.Function.Name != "" && call.Name != chunk.Function.Name {
				call.Name = chunk.Function.Name
				changed = true
			}
			if chunk.Function.Arguments != "" {
				call.Arguments += chunk.Function.Arguments
				changed = true
			}
		}
	}
	return changed
}

// find returns the position in calls of the call with index, or -1 when no
// call has it yet.
func (t *toolCalls) find(index int) int {
	for i := range t.calls {
		if t.calls[i].Index == index {
			return i
		}
	}
	return -1
}

// list returns a copy of the calls accumulated so far, in order.
func (t *toolCalls) list() []ToolCall {
	return append([]ToolCall(nil), t.calls...)
}
