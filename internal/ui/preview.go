package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/taziksh/beeper-tui/internal/api"
)

// previewLoadedMsg is the preview-pane counterpart of messagesLoadedMsg; it
// never touches conversation state.
type previewLoadedMsg struct {
	chatID   string
	messages []api.Message
	err      error
}

func (m Model) togglePreview() (Model, tea.Cmd) {
	if m.mode != ModeList {
		return m, nil
	}
	m.previewOn = !m.previewOn
	if !m.previewOn {
		return m, nil
	}
	return m, m.previewLoad()
}

// previewLoad returns nil when the pane is off or the chat is already cached,
// so movement keys can call it unconditionally.
func (m Model) previewLoad() tea.Cmd {
	if !m.previewOn || m.mode != ModeList {
		return nil
	}
	if m.selected < 0 || m.selected >= len(m.chats) {
		return nil
	}
	if !m.tab.includes(m.chats[m.selected]) {
		return nil
	}
	chatID := m.chats[m.selected].ID
	if _, ok := m.previewCache[chatID]; ok {
		return nil
	}
	client := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		msgs, err := client.ListMessages(ctx, chatID)
		return previewLoadedMsg{chatID: chatID, messages: msgs, err: err}
	}
}

func (m Model) applyPreviewLoaded(msg previewLoadedMsg) Model {
	if msg.err != nil {
		if m.previewErr == nil {
			m.previewErr = map[string]error{}
		}
		m.previewErr[msg.chatID] = msg.err
		return m
	}
	if m.previewCache == nil {
		m.previewCache = map[string][]api.Message{}
	}
	m.previewCache[msg.chatID] = msg.messages
	delete(m.previewErr, msg.chatID)
	return m
}
