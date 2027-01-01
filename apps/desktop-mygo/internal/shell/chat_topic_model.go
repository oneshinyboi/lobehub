package shell

import (
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// topicModelChoice returns the model choice a saved conversation pins: its
// Model and Provider when both are set, zero when either is missing.
func topicModelChoice(t history.Topic) modelChoice {
	choice := modelChoice{ProviderID: t.Provider, ModelID: t.Model}
	if !choice.configured() {
		return modelChoice{}
	}
	return choice
}

// resetChatModel clears the chat's model update state: no request in flight
// and no model error line. An answer still on its way is dropped. It runs
// when a chat opens or closes, when a conversation is selected or a new chat
// starts.
func (sh *Shell) resetChatModel() {
	if sh.chatModelBusy == nil {
		return
	}
	sh.chatModelSeq++
	sh.chatModelBusy.Set(false)
	if sh.chatModelErr != nil {
		sh.chatModelErr.Set("")
	}
}

// resetChatTopicModel returns the open chat's pinned model to none and
// clears its model update state: the chat is closing or back to a new chat,
// whose model is the agent's override or the agent's own again.
func (sh *Shell) resetChatTopicModel() {
	sh.resetChatModel()
	if sh.chatTopicModel != nil {
		sh.chatTopicModel.Set(modelChoice{})
	}
}

// bindChatTopicModel makes t the model the open conversation pins — a
// conversation was selected — and clears the chat's model update state.
func (sh *Shell) bindChatTopicModel(t history.Topic) {
	sh.resetChatModel()
	if sh.chatTopicModel != nil {
		sh.chatTopicModel.Set(topicModelChoice(t))
	}
}

// applyTopicModel mirrors the open conversation's pinned model from the
// loaded conversations into chatTopicModel: the selected topic's Model and
// Provider when both are set, or those of the topic the open chat already
// saves to (a new chat whose first send created it); zero when that
// conversation pins none (or the chat has no conversation), so the agent's
// override or the agent's own Provider and Model apply. A conversation whose
// row is not loaded keeps the model the chat already shows.
func (sh *Shell) applyTopicModel(st history.State) {
	if sh.chatTopicModel == nil {
		return
	}
	id := st.SelectedTopicId
	if id == "" {
		id = sh.chatSaveTopicId
	}
	if id == "" {
		sh.chatTopicModel.Set(modelChoice{})
		return
	}
	for _, t := range st.Topics {
		if t.Id == id {
			sh.chatTopicModel.Set(topicModelChoice(t))
			return
		}
	}
}

// setTopicModel pins choice on the saved conversation topicId through the
// history manager in the background: the chat's model error line clears and
// the model chip is disabled while the request is in flight. On success
// the chat shows and sends with choice; on failure the model error line
// shows the error and the conversation keeps its previous model.
func (sh *Shell) setTopicModel(topicId string, choice modelChoice) {
	if sh.hist == nil || sh.chatCtx == nil || sh.chatModelBusy == nil {
		return
	}
	c := sh.chatCtx
	if sh.chatModelErr != nil {
		sh.chatModelErr.Set("")
	}
	sh.chatModelBusy.Set(true)
	sh.chatModelSeq++
	seq := sh.chatModelSeq
	go func() {
		err := sh.hist.SetTopicModel(topicId, choice.ModelID, choice.ProviderID)
		c.Post(func() { sh.finishTopicModel(seq, topicId, choice, err) })
	}()
}

// finishTopicModel ends a model update on the main thread: the model chip
// is enabled again and, on success, the open conversation shows
// choice. A failure's message becomes the chat's model error line and the
// conversation keeps its previous model. An answer for a chat or
// conversation that changed meanwhile is dropped.
func (sh *Shell) finishTopicModel(seq int, topicId string, choice modelChoice, err error) {
	if sh.chatModelBusy == nil || seq != sh.chatModelSeq {
		return
	}
	sh.chatModelBusy.Set(false)
	if err != nil {
		if sh.chatModelErr != nil {
			sh.chatModelErr.Set(err.Error())
		}
		return
	}
	if sh.chatSaveTopicId == topicId && sh.chatTopicModel != nil {
		sh.chatTopicModel.Set(choice)
		// A model switch drops the topic's old effort pin — the server
		// clears it the same way (updateModelPin strips the stale
		// reasoningConfig); the new model follows the agent's pick.
		sh.setTopicEffortPin(topicId, "")
	}
}
