package trpc

import (
	"fmt"
	"strings"
)

// Error is a tRPC error envelope mapped to a typed Go error.
type Error struct {
	Message    string
	Code       string
	HTTPStatus int
	Path       string
}

// Error implements the error interface.
func (e *Error) Error() string {
	var builder strings.Builder
	builder.WriteString("trpc error")
	if e.Code != "" {
		builder.WriteString(" ")
		builder.WriteString(e.Code)
	}
	if e.HTTPStatus != 0 {
		fmt.Fprintf(&builder, " (HTTP %d)", e.HTTPStatus)
	}
	if e.Path != "" {
		builder.WriteString(" ")
		builder.WriteString(e.Path)
	}
	if e.Message != "" {
		builder.WriteString(": ")
		builder.WriteString(e.Message)
	}
	return builder.String()
}
