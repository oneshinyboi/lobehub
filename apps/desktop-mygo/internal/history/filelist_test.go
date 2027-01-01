package history_test

import (
	"slices"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerLoadsMessageFileList checks the message.getMessages parser reads
// each message's fileList array — ChatFileItem's id and name — into
// history.Message.Files in the order sent, gives a message without a fileList
// an empty list, and still leaves out messages of other roles.
func TestManagerLoadsMessageFileList(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{
			Id:      "m-1",
			Role:    "user",
			Content: strptr("Here are the files"),
			Files:   []string{sessiontest.FileId("notes.txt"), sessiontest.FileId("report.pdf")},
		},
		sessiontest.Message{
			Id:      "m-2",
			Role:    "assistant",
			Content: strptr("Got them"),
			Files:   []string{sessiontest.FileId("summary.pdf")},
		},
		sessiontest.Message{Id: "m-3", Role: "user", Content: strptr("No attachments")},
		sessiontest.Message{
			Id:      "m-4",
			Role:    "tool",
			Content: strptr("tool output"),
			Files:   []string{sessiontest.FileId("tool.log")},
		},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages to load", func() bool {
		return m.State().MessagesStatus == history.Ready
	})
	st := m.State()
	if len(st.Messages) != 3 {
		t.Fatalf("messages = %+v, want 3 (user and assistant only)", st.Messages)
	}

	wantUser := []history.File{
		{Id: sessiontest.FileId("notes.txt"), Name: "notes.txt"},
		{Id: sessiontest.FileId("report.pdf"), Name: "report.pdf"},
	}
	if got := st.Messages[0].Files; !slices.Equal(got, wantUser) {
		t.Errorf("user message files = %+v, want %+v (fileList in order)", got, wantUser)
	}
	wantAssistant := []history.File{{Id: sessiontest.FileId("summary.pdf"), Name: "summary.pdf"}}
	if got := st.Messages[1].Files; !slices.Equal(got, wantAssistant) {
		t.Errorf("assistant message files = %+v, want %+v", got, wantAssistant)
	}
	if got := st.Messages[2].Files; len(got) != 0 {
		t.Errorf("message without fileList files = %+v, want an empty list", got)
	}
}
