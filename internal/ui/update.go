package ui

import (
	"charm.land/bubbles/v2/spinner"
	"fmt"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/taziksh/beeper-tui/internal/api"
)

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadChatsCmd(), m.loadContactsCmd(), m.loadSelfUsersCmd(), m.waitForWSEvent(), pollTick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch tick := msg.(type) {
	case skyFrame:
		a := &m.motion
		a.location, a.velocity = glide.Update(a.location, a.velocity, a.target)
		if math.Abs(a.location-a.target) < 0.002 && math.Abs(a.velocity) < 0.025 {
			a.location, a.velocity, a.running = a.target, 0, false
			return m, nil
		}
		return m, nextSky()
	case spinner.TickMsg:
		if !m.busy() {
			m.motion.spinning = false
			return m, nil
		}
		var cmd tea.Cmd
		m.motion.spinner, cmd = m.motion.spinner.Update(tick)
		return m, cmd
	}
	next, cmd := m.handleEvent(msg)
	var previews tea.Cmd
	switch msg.(type) {
	case messagesLoadedMsg, messagesRefreshedMsg, mediaPreviewMsg, tea.WindowSizeMsg, tea.ImageSupportMsg, wsEventMsg:
		previews = next.loadPreviewsCmd()
	default:
		if next.msgOffset != m.msgOffset || next.mode != m.mode || next.focus != m.focus {
			previews = next.loadPreviewsCmd()
		}
	}
	motion := next.animate(m)
	return next, tea.Batch(cmd, previews, motion)
}

func (m Model) handleEvent(msg tea.Msg) (Model, tea.Cmd) {
	if debugLog != nil {
		defer logSlow(fmt.Sprintf("update %T", msg), time.Now())
	}
	if next, cmd, ok := m.updateMediaAction(msg); ok {
		return next, cmd
	}
	switch msg := msg.(type) {
	case relayYank:
		if msg.chat == m.currentChatID {
			m.mediaErr = msg.err
			m.mediaStatus = "Copied"
		}
		return m, nil
	case chatsLoadedMsg:
		// Pin the user's selection across the re-sort by chat ID, so unread
		// chats can float to the top without the cursor jumping to a different
		// chat. An empty prior selection (initial load) resolves to index 0.
		var selectedID string
		if m.selected < len(m.chats) {
			selectedID = m.chats[m.selected].ID
		}
		chats := resolveChatTitles(msg.chats, m.contacts)
		sortChats(chats)
		m.chats = chats
		if selectedID != "" {
			m.selected = reselectByID(m.chats, selectedID)
		}
		m.loadingChats = false
		if m.mode == ModeList {
			m = m.selectFirstVisibleChat()
		}
		m = m.clampWindow()
		m, saveCmd := m.maybeSaveCache()
		return m, tea.Batch(m.previewLoad(), saveCmd)
	case previewLoadedMsg:
		return m.applyPreviewLoaded(msg), nil
	case wsEventMsg:
		m, cmd := m.applyWSEvent(msg.event)
		return m, tea.Batch(cmd, m.waitForWSEvent())
	case contactsLoadedMsg:
		return m.applyContactsLoaded(msg.contacts), nil
	case chatRefreshedMsg:
		m = m.applyChatRefreshed(resolveChatTitles([]api.Chat{msg.chat}, m.contacts)[0])
		return m.maybeSaveCache()
	case pollTickMsg:
		return m.applyPollTick()
	case messagesRefreshedMsg:
		m = m.applyMessagesRefreshed(msg)
		return m, nil
	case messagesLoadedMsg:
		if msg.chatID == m.currentChatID {
			m.messages = msg.messages
			m.loadingMsgs = false
			// Land on the first unread message so new content is at the top of
			// the viewport; with nothing unread, fall back to the bottom.
			if u := firstUnreadIndex(m.messages); u >= 0 {
				m.msgOffset = u
				m.msgSelected = u
				m = m.clampWindow()
			} else {
				m.msgSelected = len(m.messages) - 1
				m.msgOffset = m.maxMsgOffset()
			}
		}
		return m, nil
	case searchLoadedMsg:
		if m.mode == ModeSearch && msg.query == m.searchQuery {
			m.searchResults = msg.results
			m.searchSelected = 0
			m.searchOffset = 0
			m.searchLoading = false
			m.searchErr = nil
		}
		return m.clampWindow(), nil
	case selfUsersLoadedMsg:
		m.selfUsers = msg.users
		return m, nil
	case tea.ImageSupportMsg:
		m.imageSupport = msg
		return m.clampWindow(), nil
	case mediaPreviewMsg:
		m.decoding = max(0, m.decoding-1)
		if _, wanted := m.mediaPreviews[msg.key]; !wanted {
			return m, nil
		}
		m.mediaPreviews[msg.key] = mediaPreview{pic: msg.pic, err: msg.err}
		// A finished preview changes message heights; re-pin the window.
		return m.clampWindow(), nil
	case openResultMsg:
		m.mediaErr = msg.err
		return m, nil
	case clipboardImageMsg:
		if msg.err != nil {
			m.composeErr = msg.err
			return m, nil
		}
		m.composeErr = nil
		m.composeAtts = append(m.composeAtts, msg.path)
		return m, nil
	case tea.PasteMsg:
		return m.handlePaste(msg.Content)
	case reactResultMsg:
		if msg.err != nil {
			m.reactErr = msg.err
			// Reload to roll back the optimistic reaction change.
			if msg.chatID == m.currentChatID {
				return m, m.loadMessagesCmd(msg.chatID)
			}
		}
		return m, nil
	case sendResultMsg:
		if msg.err != nil {
			if m.failedSends == nil {
				m.failedSends = map[string]failedSend{}
			}
			m.failedSends[msg.localID] = failedSend{reason: sendErrReason(msg.err), text: msg.text, atts: msg.atts}
			// The send call can error after the bridge dispatched (iMessage
			// attachments). Refetch to reconcile: if the server has the
			// message, the failure flag clears with the optimistic row.
			if m.currentChatID != "" {
				return m, m.refreshMessagesCmd(m.currentChatID)
			}
		}
		return m, nil
	case archiveResultMsg:
		if msg.chatID != m.archivingChatID {
			return m, nil
		}
		m.archivingChatID = ""
		if msg.err != nil {
			m.archiveErr = msg.err
			return m, nil
		}
		m.archiveErr = nil
		m = m.applyArchive(msg.chatID, msg.archived)
		return m, m.previewLoad()
	case errMsg:
		if msg.searchQuery != "" {
			if m.mode == ModeSearch && msg.searchQuery == m.searchQuery {
				m.searchErr = msg.err
				m.searchLoading = false
			}
			return m, nil
		}
		if msg.chatID != "" {
			// Conversation-load error: scope it to the conversation body so the
			// list stays reachable via q. Ignore errors for a stale chat.
			if msg.chatID == m.currentChatID {
				m.convErr = msg.err
				m.loadingMsgs = false
			}
			return m, nil
		}
		// With chats already on screen (warm start, or a refetch after a
		// reconnect), a failed list fetch must not replace the inbox with the
		// onboarding screen. The poll loop keeps retrying.
		if len(m.chats) > 0 {
			m.loadingChats = false
			return m, nil
		}
		m.err = msg.err
		m.loadingChats = false
		m.loadingMsgs = false
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m.clampWindow(), nil
	case chatEventMsg:
		return m.applyChatEvent(msg.ev)
	case chatModelMsg:
		m.chatDetecting = false
		m.chatChecked = true
		if msg.err != nil {
			m.chatErr = msg.err
			return m, nil
		}
		m.chatErr = nil
		m.chatModel = msg.id
		return m, nil
	case tea.KeyPressMsg:
		if m.paletteOpen() {
			return m.paletteKey(msg.String(), msg.Text)
		}
		if m.mode == ModeInsert {
			return m.handleInsertKey(msg.String(), msg.Text)
		}
		if m.mode == ModeSearch {
			return m.handleSearchKey(msg.String(), msg.Text)
		}
		if m.mode == ModeReact {
			return m.handleReactKey(msg.String(), msg.Text)
		}
		if m.mode == ModeChatInsert {
			return m.handleChatInsertKey(msg.String(), msg.Text)
		}
		if m.mode == ModeChat {
			return m.handleChatKey(msg.String())
		}
		return m.handleKey(msg.String())
	}
	return m, nil
}
