package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// readStream reads a text/event-stream body incrementally and calls onText
// for every answer chunk in it and onReasoning for every reasoning chunk,
// in order, so the two buffers never mix.
//
// Two stream shapes arrive: the LobeHub chat route's own SSE protocol, where
// `event: text` carries a JSON string answer chunk and `event: reasoning`
// carries a JSON string reasoning chunk (an object with a string content or
// text field is accepted too), and the walking skeleton's raw OpenAI-style
// `data: {...}` lines whose `choices[0].delta.content` is the next piece of
// the answer and `choices[0].delta.reasoning_content` the next piece of its
// reasoning. The stream ends at `data: [DONE]` or at the end of the body;
// unknown events, unknown fields and empty deltas are ignored, and errors
// arrive as an `event: error` or an in-chunk error.
//
// The LobeHub protocol's `event: usage` (a ModelUsage object) and
// `event: speed` (a ModelPerformance object) carry the reply's stats: their
// numeric fields are collected into stats, last value wins, a malformed
// payload is ignored, and onStats (when not nil) is called with the stats
// collected so far after each event that changed them.
//
// The LobeHub protocol's `event: tool_calls` (a JSON array of
// StreamToolCallChunkData objects) carries the tool calls the reply makes:
// its chunks accumulate by index into calls, and onToolCalls (when not nil)
// is called with the calls accumulated so far, in first-appearance order,
// after each event that changed them. A malformed payload or element is
// ignored. A raw choices-delta stream without these events carries no stats
// and no tool calls.
func readStream(ctx context.Context, r io.Reader, onText, onReasoning func(string), stats *Stats, onStats func(Stats), onToolCalls func([]ToolCall)) error {
	if onText == nil {
		onText = func(string) {}
	}
	if onReasoning == nil {
		onReasoning = func(string) {}
	}
	var calls *toolCalls
	if onToolCalls != nil {
		calls = &toolCalls{}
	}
	br := bufio.NewReader(r)
	var event string
	var data []string

	dispatch := func(ev, payload string) (stop bool, err error) {
		return handleEvent(ev, payload, onText, onReasoning, stats, onStats, calls, onToolCalls)
	}

	for {
		line, readErr := br.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if len(data) > 0 {
					payload := strings.Join(data, "\n")
					data = data[:0]
					ev := event
					event = ""
					stop, err := dispatch(ev, payload)
					if err != nil {
						return err
					}
					if stop {
						return nil
					}
				} else {
					event = ""
				}
			case strings.HasPrefix(line, ":"):
				// A comment, such as a heartbeat: ignore it.
			default:
				field, value, found := strings.Cut(line, ":")
				if !found {
					continue
				}
				if strings.HasPrefix(value, " ") {
					value = value[1:]
				}
				switch field {
				case "event":
					event = value
				case "data":
					data = append(data, value)
					joined := strings.Join(data, "\n")
					trimmed := strings.TrimSpace(joined)
					if trimmed == "" {
						continue
					}
					if trimmed == "[DONE]" || json.Valid([]byte(joined)) {
						payload := joined
						data = data[:0]
						ev := event
						event = ""
						stop, err := dispatch(ev, payload)
						if err != nil {
							return err
						}
						if stop {
							return nil
						}
					}
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				if len(data) > 0 {
					if _, err := dispatch(event, strings.Join(data, "\n")); err != nil {
						return err
					}
				}
				return nil
			}
			if ctx != nil && ctx.Err() != nil {
				return ctx.Err()
			}
			return &Error{Cause: readErr}
		}
	}
}

// handleEvent handles one SSE event: [DONE] stops the stream; an error
// event or a chunk with an error is a stream error; an event: text payload
// (a JSON string, or an object with a string content or text field) is an
// answer chunk; an event: reasoning payload is a reasoning chunk; and a raw
// JSON object carries choices[0].delta.content and
// choices[0].delta.reasoning_content; an `event: usage` or `event: speed`
// payload collects the reply's token usage and speed into stats; and an
// `event: tool_calls` payload folds the tool call chunks it carries into
// calls (a malformed payload or element is ignored). Empty deltas and
// events and fields it does not know are ignored.
func handleEvent(event, payload string, onText, onReasoning func(string), stats *Stats, onStats func(Stats), calls *toolCalls, onToolCalls func([]ToolCall)) (stop bool, err error) {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return false, nil
	}
	if payload == "[DONE]" {
		return true, nil
	}
	if strings.EqualFold(event, "error") {
		return false, streamError(payload)
	}
	if event == "usage" || event == "speed" {
		if stats != nil {
			changed := false
			if event == "usage" {
				changed = stats.applyUsage(payload)
			} else {
				changed = stats.applySpeed(payload)
			}
			if changed && onStats != nil {
				onStats(*stats)
			}
		}
		return false, nil
	}
	if event == "tool_calls" {
		if calls != nil && onToolCalls != nil && calls.apply(payload) {
			onToolCalls(calls.list())
		}
		return false, nil
	}
	var value any
	if err := json.Unmarshal([]byte(payload), &value); err != nil {
		return false, &Error{Message: "invalid streaming response: " + excerpt([]byte(payload)), Cause: err}
	}
	switch v := value.(type) {
	case string:
		if v == "" {
			return false, nil
		}
		switch event {
		case "text":
			onText(v)
		case "reasoning":
			onReasoning(v)
		}
	case map[string]any:
		if e, ok := v["error"]; ok && e != nil {
			return false, streamErrorValue(e)
		}
		switch event {
		case "text":
			if chunk := eventField(v); chunk != "" {
				onText(chunk)
			}
			return false, nil
		case "reasoning":
			if chunk := eventField(v); chunk != "" {
				onReasoning(chunk)
			}
			return false, nil
		}
		if choices, ok := v["choices"].([]any); ok && len(choices) > 0 {
			if first, ok := choices[0].(map[string]any); ok {
				if delta, ok := first["delta"].(map[string]any); ok {
					if content, ok := delta["content"].(string); ok && content != "" {
						onText(content)
					}
					if reasoning, ok := delta["reasoning_content"].(string); ok && reasoning != "" {
						onReasoning(reasoning)
					}
				}
			}
		}
	}
	return false, nil
}

// eventField returns the chunk an event payload object carries in its
// content or text field, when either is a non-empty string.
func eventField(v map[string]any) string {
	if s, ok := v["content"].(string); ok && s != "" {
		return s
	}
	if s, ok := v["text"].(string); ok && s != "" {
		return s
	}
	return ""
}

// streamError reads the server's stream error payload (LobeHub's error
// event carries a ChatMessageError: errorType / message / body).
func streamError(payload string) *Error {
	e := &Error{}
	parseErrorBody([]byte(payload), e)
	if e.Message == "" && e.ErrorType == "" {
		e.Message = "the server reported an error while streaming"
	}
	return e
}

// streamErrorValue reads an in-stream `error` field of a chunk.
func streamErrorValue(v any) *Error {
	e := &Error{}
	if b, err := json.Marshal(v); err == nil {
		parseErrorBody(b, e)
	}
	if e.Message == "" && e.ErrorType == "" {
		e.Message = "the server reported an error while streaming"
	}
	return e
}
