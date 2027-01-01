package history_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// manyTopics returns count conversations for an agent, numbered from 1:
// ids t-1, t-2, … titled "Chat 1", "Chat 2", …
func manyTopics(count int) []sessiontest.Topic {
	topics := make([]sessiontest.Topic, 0, count)
	for i := 1; i <= count; i++ {
		topics = append(topics, sessiontest.Topic{
			Id:    fmt.Sprintf("t-%d", i),
			Title: strptr(fmt.Sprintf("Chat %d", i)),
		})
	}
	return topics
}

// TestManagerLoadMoreTopics checks loading the next page of conversations
// with topic.getTopics: the first load requests current 0 with pageSize 50
// and records the server's total; LoadMoreTopics requests the next page
// index ({agentId, pageSize: 50, current: 1}), appends the rows in server
// order and updates the total.
func TestManagerLoadMoreTopics(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", manyTopics(60)...)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the first page", func() bool {
		st := m.State()
		return st.TopicsStatus == history.Ready && len(st.Topics) == history.TopicsPageSize
	})
	st := m.State()
	if st.TopicsTotal != 60 {
		t.Errorf("topics total = %d, want the server's 60", st.TopicsTotal)
	}
	if len(st.Topics) != history.TopicsPageSize {
		t.Fatalf("first page = %d topics, want %d", len(st.Topics), history.TopicsPageSize)
	}
	if st.Topics[0].Id != "t-1" || st.Topics[history.TopicsPageSize-1].Id != "t-50" {
		t.Errorf("first page = %s … %s, want t-1 … t-50",
			st.Topics[0].Id, st.Topics[history.TopicsPageSize-1].Id)
	}

	if err := m.LoadMoreTopics("agt-1"); err != nil {
		t.Fatalf("LoadMoreTopics: %v", err)
	}
	st = m.State()
	if len(st.Topics) != 60 {
		t.Fatalf("topics after LoadMoreTopics = %d, want 60", len(st.Topics))
	}
	if st.TopicsTotal != 60 {
		t.Errorf("topics total after LoadMoreTopics = %d, want 60", st.TopicsTotal)
	}
	for i, topic := range st.Topics {
		if want := fmt.Sprintf("t-%d", i+1); topic.Id != want {
			t.Errorf("topic %d = %s, want %s in server order", i, topic.Id, want)
		}
	}
	if st.TopicsStatus != history.Ready {
		t.Errorf("topics status after LoadMoreTopics = %q, want ready", st.TopicsStatus)
	}

	reqs := trpcRequestsOf(stub, "topic.getTopics")
	if len(reqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the load and the next page)", len(reqs))
	}
	first := decodeTRPCInput(t, reqs[0].Input)
	if first["agentId"] != "agt-1" || first["pageSize"] != float64(history.TopicsPageSize) ||
		first["current"] != float64(0) {
		t.Errorf("first request input = %v, want {agentId: agt-1, pageSize: %d, current: 0}",
			first, history.TopicsPageSize)
	}
	next := reqs[1]
	if next.Method != "GET" {
		t.Errorf("next page method = %q, want GET", next.Method)
	}
	if next.Path != "/trpc/lambda/topic.getTopics" {
		t.Errorf("next page path = %q, want /trpc/lambda/topic.getTopics", next.Path)
	}
	if next.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("next page Authorization = %q, want Bearer %s", next.Authorization, sessiontest.AccessToken)
	}
	nextInput := decodeTRPCInput(t, next.Input)
	if nextInput["agentId"] != "agt-1" || nextInput["pageSize"] != float64(history.TopicsPageSize) ||
		nextInput["current"] != float64(1) {
		t.Errorf("next page input = %v, want {agentId: agt-1, pageSize: %d, current: 1}",
			nextInput, history.TopicsPageSize)
	}
	if len(nextInput) != 3 {
		t.Errorf("next page input = %v, want only agentId, pageSize and current", nextInput)
	}
}

// TestManagerLoadMoreTopicsSkipsLoadedRows checks that a next page carrying
// a conversation already loaded (by id) appends only the rows not listed, in
// server order, and still updates the total.
func TestManagerLoadMoreTopicsSkipsLoadedRows(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", manyTopics(60)...)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the first page", func() bool {
		st := m.State()
		return st.TopicsStatus == history.Ready && len(st.Topics) == history.TopicsPageSize
	})

	// The page at index 50 starts with t-50 again — a conversation already
	// loaded — followed by t-51 … t-55.
	overlapping := append(manyTopics(50), sessiontest.Topic{Id: "t-50", Title: strptr("Chat 50")})
	overlapping = append(overlapping, manyTopics(60)[50:55]...)
	stub.SetTopics("agt-1", overlapping...)

	if err := m.LoadMoreTopics("agt-1"); err != nil {
		t.Fatalf("LoadMoreTopics: %v", err)
	}
	st := m.State()
	if len(st.Topics) != 55 {
		t.Fatalf("topics after the overlapping page = %d, want 55 (t-50 not repeated)", len(st.Topics))
	}
	for i, topic := range st.Topics {
		if want := fmt.Sprintf("t-%d", i+1); topic.Id != want {
			t.Errorf("topic %d = %s, want %s", i, topic.Id, want)
		}
	}
	if st.TopicsTotal != 56 {
		t.Errorf("topics total after the overlapping page = %d, want the server's 56", st.TopicsTotal)
	}
}

// TestManagerLoadMoreTopicsFailure checks that a failed next page returns an
// error with the server's message and changes nothing: the loaded rows, the
// total and the ready state stay as they were.
func TestManagerLoadMoreTopicsFailure(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", manyTopics(60)...)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the first page", func() bool {
		st := m.State()
		return st.TopicsStatus == history.Ready && len(st.Topics) == history.TopicsPageSize
	})
	stub.FailTopics(500, "the topic store is down")

	err := m.LoadMoreTopics("agt-1")
	if err == nil {
		t.Fatalf("LoadMoreTopics error = nil, want the server's failure")
	}
	for _, want := range []string{"Could not load conversations", "HTTP 500", "the topic store is down"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("LoadMoreTopics error = %q, want it to contain %q", err.Error(), want)
		}
	}
	st := m.State()
	if len(st.Topics) != history.TopicsPageSize || st.TopicsTotal != 60 {
		t.Errorf("state after the failed page = %d topics of %d, want the loaded %d of 60 kept",
			len(st.Topics), st.TopicsTotal, history.TopicsPageSize)
	}
	if st.TopicsStatus != history.Ready || st.TopicsError != "" {
		t.Errorf("topics status after the failed page = %q error %q, want ready with no error",
			st.TopicsStatus, st.TopicsError)
	}
	if got := len(trpcRequestsOf(stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests = %d, want 2 (the load and the failed page)", got)
	}
}

// TestManagerRemoveTopicUpdatesTotal checks that deleting a loaded
// conversation lowers TopicsTotal with it, never below the conversations
// still loaded: a list that showed every conversation keeps hiding Show
// more, and a list with unloaded pages keeps counting them.
func TestManagerRemoveTopicUpdatesTotal(t *testing.T) {
	t.Run("every conversation loaded", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
		if st := m.State(); len(st.Topics) != 2 || st.TopicsTotal != 2 {
			t.Fatalf("history after the load = %d of %d, want 2 of 2", len(st.Topics), st.TopicsTotal)
		}

		if err := m.RemoveTopic("t-2"); err != nil {
			t.Fatalf("RemoveTopic: %v", err)
		}
		st := m.State()
		if len(st.Topics) != 1 || st.Topics[0].Id != "t-1" {
			t.Errorf("topics after the delete = %+v, want only t-1", st.Topics)
		}
		if st.TopicsTotal != 1 {
			t.Errorf("topics total after the delete = %d, want 1 (the deleted conversation is not counted)",
				st.TopicsTotal)
		}

		if err := m.RemoveTopic("t-1"); err != nil {
			t.Fatalf("RemoveTopic of the last topic: %v", err)
		}
		st = m.State()
		if len(st.Topics) != 0 || st.TopicsTotal != 0 {
			t.Errorf("history after deleting the last topic = %d of %d, want 0 of 0",
				len(st.Topics), st.TopicsTotal)
		}
	})

	t.Run("more pages left", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", manyTopics(60)...)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the first page", func() bool {
			st := m.State()
			return st.TopicsStatus == history.Ready && len(st.Topics) == history.TopicsPageSize
		})

		if err := m.RemoveTopic("t-3"); err != nil {
			t.Fatalf("RemoveTopic: %v", err)
		}
		st := m.State()
		if len(st.Topics) != history.TopicsPageSize-1 {
			t.Fatalf("topics after the delete = %d, want %d", len(st.Topics), history.TopicsPageSize-1)
		}
		if st.TopicsTotal != 59 {
			t.Errorf("topics total after the delete = %d, want 59 (60 less the deleted one)", st.TopicsTotal)
		}
		for _, topic := range st.Topics {
			if topic.Id == "t-3" {
				t.Errorf("deleted t-3 still listed: %+v", st.Topics)
			}
		}
	})
}
