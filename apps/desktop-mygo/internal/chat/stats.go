package chat

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Stats is the token usage and generation speed the server reported for one
// assistant reply, from LobeHub's own SSE `usage` and `speed` events. A nil
// field is one the server did not report as a number.
type Stats struct {
	// TotalTokens is ModelUsage.totalTokens, the reply's total token count.
	TotalTokens *float64
	// TotalInputTokens is ModelUsage.totalInputTokens, the prompt's token count.
	TotalInputTokens *float64
	// TotalOutputTokens is ModelUsage.totalOutputTokens, the reply's token count.
	TotalOutputTokens *float64
	// TPS is ModelPerformance.tps, the generation speed in tokens per second.
	TPS *float64
	// TTFT is ModelPerformance.ttft, the time to the first token in
	// milliseconds.
	TTFT *float64
}

// applyUsage collects the numeric totalTokens, totalInputTokens and
// totalOutputTokens fields of a `usage` event's ModelUsage object; a later
// value replaces an earlier one. A payload that is not a JSON object is
// ignored, and a field that is not a number is left as it was. It reports
// whether any field changed.
func (s *Stats) applyUsage(payload string) bool {
	obj := jsonObject(payload)
	if obj == nil {
		return false
	}
	changed := false
	if v, ok := numberField(obj, "totalTokens"); ok {
		s.TotalTokens = &v
		changed = true
	}
	if v, ok := numberField(obj, "totalInputTokens"); ok {
		s.TotalInputTokens = &v
		changed = true
	}
	if v, ok := numberField(obj, "totalOutputTokens"); ok {
		s.TotalOutputTokens = &v
		changed = true
	}
	return changed
}

// applySpeed collects the numeric tps and ttft fields of a `speed` event's
// ModelPerformance object; a later value replaces an earlier one, with the
// same tolerance as applyUsage. It reports whether any field changed.
func (s *Stats) applySpeed(payload string) bool {
	obj := jsonObject(payload)
	if obj == nil {
		return false
	}
	changed := false
	if v, ok := numberField(obj, "tps"); ok {
		s.TPS = &v
		changed = true
	}
	if v, ok := numberField(obj, "ttft"); ok {
		s.TTFT = &v
		changed = true
	}
	return changed
}

// jsonObject decodes payload as a JSON object; nil when the payload is not
// valid JSON or is not an object.
func jsonObject(payload string) map[string]any {
	var obj map[string]any
	if err := json.Unmarshal([]byte(payload), &obj); err != nil || obj == nil {
		return nil
	}
	return obj
}

// numberField returns obj[field] when it is a JSON number.
func numberField(obj map[string]any, field string) (float64, bool) {
	v, ok := obj[field].(float64)
	return v, ok
}

// Line formats the stats as the muted line shown under a completed reply:
// "<totalTokens> tokens · <tps> tok/s · TTFT <ttft>s", with only the parts
// the server reported. The token count is an integer: totalTokens, or the
// sum of totalInputTokens and totalOutputTokens when totalTokens is absent.
// tps takes one decimal and ttft, in milliseconds, becomes seconds with two
// decimals. A token count that is zero or negative, a non-positive speed or
// a negative time is omitted; Line returns "" when no part remains.
func (s Stats) Line() string {
	parts := make([]string, 0, 3)
	if total, ok := s.tokens(); ok {
		parts = append(parts, strconv.FormatFloat(total, 'f', 0, 64)+" tokens")
	}
	if s.TPS != nil && *s.TPS > 0 {
		parts = append(parts, strconv.FormatFloat(*s.TPS, 'f', 1, 64)+" tok/s")
	}
	if s.TTFT != nil && *s.TTFT >= 0 {
		parts = append(parts, "TTFT "+strconv.FormatFloat(*s.TTFT/1000, 'f', 2, 64)+"s")
	}
	return strings.Join(parts, " · ")
}

// tokens returns the token count the line shows — totalTokens when present,
// otherwise the sum of totalInputTokens and totalOutputTokens when both are
// present — and whether it is a positive count.
func (s Stats) tokens() (float64, bool) {
	switch {
	case s.TotalTokens != nil:
		return *s.TotalTokens, *s.TotalTokens > 0
	case s.TotalInputTokens != nil && s.TotalOutputTokens != nil:
		total := *s.TotalInputTokens + *s.TotalOutputTokens
		return total, total > 0
	default:
		return 0, false
	}
}
