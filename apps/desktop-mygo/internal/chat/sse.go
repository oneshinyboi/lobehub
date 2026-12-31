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
// for every answer delta in it and onReasoning for every reasoning delta,
// in order.
//
// The walking skeleton's stream is a sequence of `data: {...}` JSON lines
// whose `choices[0].delta.content` is the next piece of the assistant's
// answer and whose `choices[0].delta.reasoning_content` is the next piece of
// its reasoning; the two are delivered to their own callbacks, so one never
// pollutes the other. The stream ends at `data: [DONE]`; unknown fields and
// empty deltas are ignored. The server's own chat route speaks LobeHub's SSE
// protocol as well, where `event: text` carries a JSON string of the delta,
// and errors arrive as `event: error`; those are read too, and a stream that
// ends without [DONE] finishes cleanly at its end.
func readStream(ctx context.Context, r io.Reader, onText, onReasoning func(string)) error {
	if onText == nil {
		onText = func(string) {}
	}
	if onReasoning == nil {
		onReasoning = func(string) {}
	}
	br := bufio.NewReader(r)
	var event string
	var data []string

	dispatch := func(ev, payload string) (stop bool, err error) {
		return handleEvent(ev, payload, onText, onReasoning)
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
// event or a chunk with an error is a stream error; a text event carries a
// JSON string delta and a JSON object carries choices[0].delta.content and
// choices[0].delta.reasoning_content, each to its own callback. Empty
// deltas and events and fields it does not know are ignored.
func handleEvent(event, payload string, onText, onReasoning func(string)) (stop bool, err error) {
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
	var value any
	if err := json.Unmarshal([]byte(payload), &value); err != nil {
		return false, &Error{Message: "invalid streaming response: " + excerpt([]byte(payload)), Cause: err}
	}
	switch v := value.(type) {
	case string:
		if event == "text" && v != "" {
			onText(v)
		}
	case map[string]any:
		if e, ok := v["error"]; ok && e != nil {
			return false, streamErrorValue(e)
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
