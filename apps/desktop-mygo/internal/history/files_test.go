package history_test

import (
	"slices"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerCreateMessageFiles checks message.createMessage carries the ids
// of the files a message has attached: the input's files array is the ids in
// order, and a message without files sends no files field.
func TestManagerCreateMessageFiles(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	if err := m.CreateMessage(history.CreateMessageParams{
		Id:       "app-1",
		Role:     history.RoleUser,
		Content:  "Here are the files",
		AgentId:  "agt-1",
		TopicId:  "t-1",
		Model:    "gpt-4o",
		Provider: "openai",
		Files:    []string{"file-a.txt", "file-b.png"},
	}); err != nil {
		t.Fatalf("CreateMessage with files: %v", err)
	}
	input := decodeTRPCInput(t, trpcRequestFor(t, stub, "message.createMessage").Input)
	files, ok := input["files"].([]any)
	if !ok || !slices.Equal(files, []any{"file-a.txt", "file-b.png"}) {
		t.Errorf("message.createMessage input files = %v, want the file ids in order (input %v)", input["files"], input)
	}
	stored := stub.Messages("t-1")
	if len(stored) != 1 || !slices.Equal(stored[0].Files, []string{"file-a.txt", "file-b.png"}) {
		t.Errorf("stored messages = %+v, want the files kept with the message", stored)
	}

	if err := m.CreateMessage(history.CreateMessageParams{
		Id:       "app-2",
		Role:     history.RoleUser,
		Content:  "No files",
		AgentId:  "agt-1",
		TopicId:  "t-1",
		Model:    "gpt-4o",
		Provider: "openai",
	}); err != nil {
		t.Fatalf("CreateMessage without files: %v", err)
	}
	input = decodeTRPCInput(t, trpcRequestFor(t, stub, "message.createMessage").Input)
	if _, ok := input["files"]; ok {
		t.Errorf("message.createMessage input without files = %v, want no files field", input["files"])
	}
}
