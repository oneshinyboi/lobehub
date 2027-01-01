package shell

import (
	"errors"
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// reasoningEffortUpdateFailed is the error line a failed reasoning-effort
// save shows: LobeHub's reasoningEffort.updateFailed.
const reasoningEffortUpdateFailed = "Failed to update reasoning effort, please try again"

// chatEffortWrite is one reasoning-effort pick waiting to be saved: the
// scope it was taken in — a saved conversation's own pin, else the agent's
// chat config — the level, and the local pick to put back when the save
// fails.
type chatEffortWrite struct {
	ctx      *ui.Context
	topicId  string
	agentId  string
	level    string
	scopeKey string
	seq      int
	prevPin  string
	prevPick string
}

// setAgentEffortPick sets agentId's reasoning-effort pick in
// chatEffortByAgent; "" removes it.
func (sh *Shell) setAgentEffortPick(agentId, level string) {
	if sh.chatEffortByAgent == nil {
		return
	}
	next := maps.Clone(sh.chatEffortByAgent.Peek())
	if next == nil {
		next = map[string]string{}
	}
	if level == "" {
		delete(next, agentId)
	} else {
		next[agentId] = level
	}
	sh.chatEffortByAgent.Set(next)
}

// setTopicEffortPin sets a saved conversation's reasoning-effort pin in
// chatEffortByTopic; "" removes it.
func (sh *Shell) setTopicEffortPin(topicId, pin string) {
	if sh.chatEffortByTopic == nil {
		return
	}
	next := maps.Clone(sh.chatEffortByTopic.Peek())
	if next == nil {
		next = map[string]string{}
	}
	if pin == "" {
		delete(next, topicId)
	} else {
		next[topicId] = pin
	}
	sh.chatEffortByTopic.Set(next)
}

// setChatModelEffort records level as the reasoning effort of the open
// chat's current model — in an open saved conversation it pins the level on
// that conversation for the model, otherwise it sets the open agent's pick,
// so new chats of the agent use it — and saves it in the background: the
// topic's metadata.reasoningConfig through topic.updateTopicMetadata, or
// the agent's chatConfig.reasoningEffort through agent.updateAgentConfig,
// as LobeHub persists an effort. A level the model does not offer is
// ignored; a failed save puts the previous pick back and shows the
// failed-update line.
func (sh *Shell) setChatModelEffort(level string) {
	choice := sh.chatModelPeek()
	if !choice.configured() {
		return
	}
	settings, ok := modelReasoningSettings(choice.ProviderID, choice.ModelID)
	if !ok || !slices.Contains(settings.levels, level) {
		return
	}
	if sh.chatModelErr != nil {
		sh.chatModelErr.Set("")
	}
	w := chatEffortWrite{ctx: sh.chatCtx, level: level}
	if sh.chatEffortByTopic != nil {
		w.prevPin = sh.chatEffortByTopic.Peek()[sh.chatSaveTopicId]
	}
	if sh.chatEffortByAgent != nil {
		w.prevPick = sh.chatEffortByAgent.Peek()[sh.chatAgentId]
	}
	if sh.chatSaveTopicId != "" {
		w.topicId = sh.chatSaveTopicId
		w.scopeKey = "topic:" + w.topicId
		sh.setTopicEffortPin(w.topicId, chatEffortModelKey(choice)+"\x00"+level)
	} else {
		if sh.chatAgentId == "" {
			return
		}
		w.agentId = sh.chatAgentId
		w.scopeKey = "agent:" + w.agentId
		sh.setAgentEffortPick(w.agentId, level)
	}
	sh.chatEffortWriteSeq++
	w.seq = sh.chatEffortWriteSeq
	if sh.chatEffortLastSeq == nil {
		sh.chatEffortLastSeq = map[string]int{}
	}
	sh.chatEffortLastSeq[w.scopeKey] = w.seq
	if sh.chatEffortWrites == nil {
		sh.chatEffortWrites = make(chan chatEffortWrite, 64)
		go sh.runChatEffortWrites(sh.chatEffortWrites)
	}
	sh.chatEffortWrites <- w
}

// runChatEffortWrites saves the chat's reasoning-effort picks off the main
// thread, one after another in the order they were picked, so the last pick
// is the one the server keeps.
func (sh *Shell) runChatEffortWrites(jobs <-chan chatEffortWrite) {
	for job := range jobs {
		w := job
		var err error
		switch {
		case w.topicId != "":
			if sh.hist == nil {
				err = errors.New("no history manager")
			} else {
				err = sh.hist.SetTopicReasoningEffort(w.topicId, w.level)
			}
		case w.agentId != "":
			if sh.hist == nil {
				err = errors.New("no history manager")
			} else {
				err = sh.hist.SetAgentReasoningEffort(w.agentId, w.level)
			}
		}
		if w.ctx != nil {
			w.ctx.Post(func() { sh.finishChatEffortWrite(w, err) })
		}
	}
}

// finishChatEffortWrite ends a reasoning-effort save on the main thread: a
// failed save that is still its scope's latest pick puts the previous pick
// back and shows LobeHub's failed-update line; a save a later pick replaced
// leaves the later pick in place.
func (sh *Shell) finishChatEffortWrite(w chatEffortWrite, err error) {
	if err == nil || sh.chatEffortLastSeq[w.scopeKey] != w.seq {
		return
	}
	if w.topicId != "" {
		sh.setTopicEffortPin(w.topicId, w.prevPin)
	} else {
		sh.setAgentEffortPick(w.agentId, w.prevPick)
	}
	if sh.chatModelErr != nil {
		sh.chatModelErr.Set(reasoningEffortUpdateFailed)
	}
	sh.syncChatEffortSlider()
}

// seedAgentEffort stores the agent's saved reasoning effort
// (chatConfig.reasoningEffort) as its pick when this session holds none for
// the agent yet, so an agent saved with an effort opens with it.
func (sh *Shell) seedAgentEffort(a agents.Agent) {
	if sh.chatEffortByAgent == nil || a.Id == "" {
		return
	}
	if _, ok := sh.chatEffortByAgent.Peek()[a.Id]; ok {
		return
	}
	level := agentChatReasoningEffort(a)
	if level == "" {
		return
	}
	sh.setAgentEffortPick(a.Id, level)
}

// agentChatReasoningEffort returns the reasoning effort saved on an agent's
// chatConfig, "" when none is saved.
func agentChatReasoningEffort(a agents.Agent) string {
	if a.ChatConfig == nil {
		return ""
	}
	level, _ := (*a.ChatConfig)["reasoningEffort"].(string)
	return level
}

// applyTopicEffort mirrors the reasoning-effort pins of the loaded
// conversations into chatEffortByTopic: a conversation's pin applies to the
// model it pinned (its Model and Provider), kept as "provider/model\x00level".
// A conversation this session already has a pick for keeps it.
func (sh *Shell) applyTopicEffort(st history.State) {
	if sh.chatEffortByTopic == nil {
		return
	}
	cur := sh.chatEffortByTopic.Peek()
	next := maps.Clone(cur)
	if next == nil {
		next = map[string]string{}
	}
	for _, t := range st.Topics {
		if t.Id == "" || t.Model == "" || t.Provider == "" || t.ReasoningEffort == "" {
			continue
		}
		if _, ok := next[t.Id]; ok {
			continue
		}
		next[t.Id] = t.Provider + "/" + t.Model + "\x00" + t.ReasoningEffort
	}
	if len(next) == len(cur) {
		return
	}
	sh.chatEffortByTopic.Set(next)
}
