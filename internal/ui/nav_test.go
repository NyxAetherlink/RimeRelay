package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/taziksh/beeper-tui/internal/api"
)

func chats(n int) []api.Chat {
	cs := make([]api.Chat, n)
	for i := range cs {
		cs[i] = api.Chat{ID: string(rune('a' + i%26))}
	}
	return cs
}

func msgs(n int) []api.Message {
	ms := make([]api.Message, n)
	for i := range ms {
		ms[i] = api.Message{ID: string(rune('a' + i%26))}
	}
	return ms
}

func TestCursorDown_List_Advances(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(3), selected: 0, height: 10}
	m = m.cursorDown()
	if m.selected != 1 {
		t.Errorf("selected = %d, want 1", m.selected)
	}
}

func TestCursorDown_List_ClampsBottom(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(3), selected: 2, height: 10}
	m = m.cursorDown()
	if m.selected != 2 {
		t.Errorf("selected = %d, want clamped 2", m.selected)
	}
}

func TestCursorUp_List_ClampsTop(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(3), selected: 0, height: 10}
	m = m.cursorUp()
	if m.selected != 0 {
		t.Errorf("selected = %d, want 0", m.selected)
	}
}

func TestCursorDown_EmptyList_NoPanic(t *testing.T) {
	m := Model{mode: ModeList, chats: nil, height: 10}
	m = m.cursorDown()
	if m.selected != 0 {
		t.Errorf("selected = %d, want 0", m.selected)
	}
}

func TestJumpBottom_List(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(5), selected: 0, height: 10}
	m = m.jumpBottom()
	if m.selected != 4 {
		t.Errorf("selected = %d, want 4", m.selected)
	}
}

func TestJumpTop_List(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(5), selected: 4, offset: 3, height: 10}
	m = m.jumpTop()
	if m.selected != 0 || m.offset != 0 {
		t.Errorf("selected/offset = %d/%d, want 0/0", m.selected, m.offset)
	}
}

func TestOpenSelected_SwitchesMode(t *testing.T) {
	m := Model{mode: ModeList, chats: []api.Chat{{ID: "a", Title: "Alice"}}, selected: 0}
	m2, cmd := m.openSelected()
	if m2.mode != ModeConversation {
		t.Error("mode should be ModeConversation")
	}
	if m2.currentChatID != "a" {
		t.Errorf("currentChatID = %q, want a", m2.currentChatID)
	}
	if !m2.loadingMsgs {
		t.Error("loadingMsgs should be true while fetching")
	}
	if cmd == nil {
		t.Error("openSelected should return a command")
	}
}

func TestOpenSelected_EmptyList_NoOp(t *testing.T) {
	m := Model{mode: ModeList, chats: nil}
	m2, cmd := m.openSelected()
	if m2.mode != ModeList || cmd != nil {
		t.Error("opening with no chats should do nothing")
	}
}

func TestBackToList(t *testing.T) {
	m := Model{mode: ModeConversation, currentChatID: "a", messages: msgs(3)}
	m = m.backToList()
	if m.mode != ModeList {
		t.Error("mode should be ModeList")
	}
}

func TestBackToList_ClearsConvErr(t *testing.T) {
	m := Model{mode: ModeConversation, currentChatID: "a", convErr: errors.New("read error")}
	m = m.backToList()
	if m.convErr != nil {
		t.Error("returning to the list should clear the conversation error")
	}
}

func TestHandleKey_QInConversationReturnsToList(t *testing.T) {
	m := Model{mode: ModeConversation, currentChatID: "a"}
	m2, cmd := m.handleKey("q")
	if cmd != nil {
		t.Error("q in a conversation should not quit the app")
	}
	if m2.mode != ModeList {
		t.Errorf("mode = %v, want ModeList", m2.mode)
	}
}

func TestHandleKey_QInListQuits(t *testing.T) {
	m := Model{mode: ModeList}
	_, cmd := m.handleKey("q")
	if cmd == nil {
		t.Error("q in the chat list should still quit")
	}
}

func TestHandleKey_EscInConversationDoesNothing(t *testing.T) {
	m := Model{
		mode: ModeConversation, width: 80, height: 24, currentChatID: "a",
		chats:   []api.Chat{{ID: "a", Title: "Alice"}, {ID: "b", Title: "Dev Team"}},
		convErr: errors.New("read error"),
	}
	m2, _ := m.handleKey("esc")
	if m2.mode != ModeConversation {
		t.Errorf("esc should stay in conversation mode, mode = %v", m2.mode)
	}
	out := m2.render()
	if !strings.Contains(out, "read error") {
		t.Errorf("esc should not clear the conversation error: %q", out)
	}
}

func TestHandleKey_QAfterConvErrorReturnsToList(t *testing.T) {
	m := Model{
		mode: ModeConversation, width: 80, height: 24, currentChatID: "a",
		chats:   []api.Chat{{ID: "a", Title: "Alice"}, {ID: "b", Title: "Dev Team"}},
		convErr: errors.New("read error"),
	}
	m2, _ := m.handleKey("q")
	if m2.mode != ModeList {
		t.Errorf("q should return to the list, mode = %v", m2.mode)
	}
	out := m2.render()
	if strings.Contains(out, "read error") {
		t.Errorf("the error must not persist after returning to the list: %q", out)
	}
	if !strings.Contains(out, "Dev Team") {
		t.Errorf("list should be visible after q: %q", out)
	}
}

func TestOpenSelected_ClearsStaleConvErr(t *testing.T) {
	m := Model{mode: ModeList, chats: []api.Chat{{ID: "a", Title: "Alice"}}, selected: 0, convErr: errors.New("old error")}
	m2, _ := m.openSelected()
	if m2.convErr != nil {
		t.Error("opening a chat should clear any stale conversation error")
	}
}

func TestConversationScroll_DownAndClamp(t *testing.T) {
	// height 7 -> visibleRows 5. 20 messages -> maxMsgOffset 15.
	m := Model{mode: ModeConversation, messages: msgs(20), height: 7}
	for i := 0; i < 100; i++ {
		m = m.cursorDown()
	}
	if m.msgOffset != 15 {
		t.Errorf("msgOffset = %d, want clamped 15", m.msgOffset)
	}
}

func TestConversationScroll_JumpTopBottom(t *testing.T) {
	m := Model{mode: ModeConversation, messages: msgs(20), height: 7, msgOffset: 10}
	m = m.jumpTop()
	if m.msgOffset != 0 {
		t.Errorf("after jumpTop msgOffset = %d, want 0", m.msgOffset)
	}
	m = m.jumpBottom()
	if m.msgOffset != 15 {
		t.Errorf("after jumpBottom msgOffset = %d, want 15", m.msgOffset)
	}
}

func TestHalfPageDown_List(t *testing.T) {
	// height 12 -> visibleRows 10 -> step 5.
	m := Model{mode: ModeList, chats: chats(20), selected: 0, height: 12}
	m, _ = m.handleKey("ctrl+d")
	if m.selected != 5 {
		t.Errorf("selected = %d, want 5", m.selected)
	}
}

func TestHalfPageUp_List_ClampsTop(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(20), selected: 3, height: 12}
	m, _ = m.handleKey("ctrl+u")
	if m.selected != 0 {
		t.Errorf("selected = %d, want clamped 0", m.selected)
	}
}

func TestHalfPageDown_List_ClampsBottom(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(20), selected: 18, height: 12}
	m, _ = m.handleKey("ctrl+d")
	if m.selected != 19 {
		t.Errorf("selected = %d, want clamped 19", m.selected)
	}
}

func TestHalfPageDown_Conversation(t *testing.T) {
	// height 7 -> visibleRows 5 -> step 2.
	m := Model{mode: ModeConversation, messages: msgs(20), height: 7}
	m, _ = m.handleKey("ctrl+d")
	if m.msgSelected != 2 {
		t.Errorf("msgSelected = %d, want 2", m.msgSelected)
	}
}

func TestHalfPageUp_Conversation_ClampsTop(t *testing.T) {
	m := Model{mode: ModeConversation, messages: msgs(20), height: 7, msgOffset: 1}
	m, _ = m.handleKey("ctrl+u")
	if m.msgOffset != 0 {
		t.Errorf("msgOffset = %d, want 0", m.msgOffset)
	}
}

func TestHalfPage_EmptyList_NoPanic(t *testing.T) {
	m := Model{mode: ModeList, chats: nil, height: 12}
	m, _ = m.handleKey("ctrl+d")
	if m.selected != 0 {
		t.Errorf("selected = %d, want 0", m.selected)
	}
}

func TestSearchOpensSelectedMessageResultChat(t *testing.T) {
	m := Model{
		mode:  ModeSearch,
		chats: []api.Chat{{ID: "a", Title: "Alice"}, {ID: "b", Title: "Dev Team"}, {ID: "c", Title: "Carla"}},
		searchResults: []api.MessageSearchResult{
			{Message: api.Message{ID: "m1", ChatID: "a", Text: "first"}},
			{Message: api.Message{ID: "m2", ChatID: "b", Text: "second"}},
		},
		searchSelected: 1,
		height:         10,
	}
	m, cmd := m.handleSearchKey("enter", "")
	if m.mode != ModeConversation || m.currentChatID != "b" {
		t.Errorf("opened chat = mode %v id %q, want conversation b", m.mode, m.currentChatID)
	}
	if m.selected != 1 {
		t.Errorf("selected = %d, want matching chat index 1", m.selected)
	}
	if cmd == nil {
		t.Error("enter on a message search result should load the selected chat")
	}
}

func TestSearchEscClearsFilter(t *testing.T) {
	m := Model{
		mode:           ModeSearch,
		searchQuery:    "ali",
		searchResults:  []api.MessageSearchResult{{Message: api.Message{ID: "m1", ChatID: "a"}}},
		searchSelected: 1,
		searchLoading:  true,
		chats:          []api.Chat{{ID: "a", Title: "Alice"}},
	}
	m, cmd := m.handleSearchKey("esc", "")
	if cmd != nil {
		t.Error("esc in search should not issue a command")
	}
	if m.mode != ModeList {
		t.Errorf("mode = %v, want ModeList", m.mode)
	}
	if m.searchQuery != "" {
		t.Errorf("searchQuery = %q, want empty", m.searchQuery)
	}
	if len(m.searchResults) != 0 || m.searchLoading {
		t.Errorf("search state not cleared: results=%d loading=%v", len(m.searchResults), m.searchLoading)
	}
}

func TestSearchTypingStartsMessageSearch(t *testing.T) {
	m := Model{mode: ModeSearch}
	m, cmd := m.handleSearchKey("d", "d")
	if m.searchQuery != "d" {
		t.Errorf("searchQuery = %q, want d", m.searchQuery)
	}
	if !m.searchLoading {
		t.Error("searchLoading = false, want true")
	}
	if cmd == nil {
		t.Error("typing a search query should issue a message search command")
	}
}

func TestHandleKey_I_EntersInsertFromConversation(t *testing.T) {
	m := Model{mode: ModeConversation, currentChatID: "a"}
	m2, _ := m.handleKey("i")
	if m2.mode != ModeInsert {
		t.Errorf("mode = %v, want ModeInsert", m2.mode)
	}
}

func TestHandleKey_I_IgnoredInList(t *testing.T) {
	m := Model{mode: ModeList, chats: chats(2)}
	m2, _ := m.handleKey("i")
	if m2.mode != ModeList {
		t.Errorf("mode = %v, want ModeList (i is a no-op in the list)", m2.mode)
	}
}

func TestHandleKey_A_ArchivesSelectedChat(t *testing.T) {
	m := Model{mode: ModeList, chats: []api.Chat{{ID: "a"}, {ID: "b"}}, selected: 1}
	m2, cmd := m.handleKey("a")
	if m2.archivingChatID != "b" {
		t.Errorf("archivingChatID = %q, want b", m2.archivingChatID)
	}
	if cmd == nil {
		t.Error("archive should issue a command")
	}
}

func TestHandleKey_A_AttachesWithoutArchivingConversation(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	m := Model{mode: ModeConversation, currentChatID: "a", chats: []api.Chat{{ID: "a"}}, visual: true}
	next, cmd := m.handleKey("a")
	if next.archivingChatID != "" || next.mode != ModeInsert || next.visual || cmd == nil {
		t.Fatal("attachment shortcut must enter compose without archiving")
	}
}

func TestHandleInsertKey_TypingAppendsText(t *testing.T) {
	m := Model{mode: ModeInsert}
	m, _ = m.handleInsertKey("h", "h")
	m, _ = m.handleInsertKey("i", "i")
	if m.input != "hi" {
		t.Errorf("input = %q, want hi", m.input)
	}
}

func TestHandleInsertKey_Backspace(t *testing.T) {
	m := Model{mode: ModeInsert, input: "hi"}
	m, _ = m.handleInsertKey("backspace", "")
	if m.input != "h" {
		t.Errorf("input = %q, want h", m.input)
	}
}

func TestHandleInsertKey_BackspaceEmpty_NoPanic(t *testing.T) {
	m := Model{mode: ModeInsert, input: ""}
	m, _ = m.handleInsertKey("backspace", "")
	if m.input != "" {
		t.Errorf("input = %q, want empty", m.input)
	}
}

func TestHandleInsertKey_EscDiscardsAndReturnsToNormal(t *testing.T) {
	m := Model{mode: ModeInsert, input: "draft", currentChatID: "a"}
	m, _ = m.handleInsertKey("esc", "")
	if m.mode != ModeConversation {
		t.Errorf("mode = %v, want ModeConversation", m.mode)
	}
	if m.input != "" {
		t.Errorf("input = %q, want empty (draft discarded)", m.input)
	}
}

func TestSendInput_AppendsOptimisticallyAndReturnsToNormal(t *testing.T) {
	m := Model{mode: ModeInsert, input: "see you at 7", currentChatID: "a", height: 24}
	m2, cmd := m.sendInput()
	if cmd == nil {
		t.Fatal("sendInput should return a send command")
	}
	if len(m2.messages) != 1 {
		t.Fatalf("messages = %d, want 1 optimistic message", len(m2.messages))
	}
	last := m2.messages[0]
	if last.Text != "see you at 7" || !last.IsFromMe {
		t.Errorf("optimistic message = %+v, want text 'see you at 7' from me", last)
	}
	if last.ID != "local:1" {
		t.Errorf("optimistic id = %q, want local:1", last.ID)
	}
	if m2.input != "" {
		t.Errorf("input = %q, want cleared", m2.input)
	}
	if m2.mode != ModeConversation {
		t.Errorf("mode = %v, want ModeConversation after send", m2.mode)
	}
}

func TestSendInput_EmptyIsNoOp(t *testing.T) {
	m := Model{mode: ModeInsert, input: "", currentChatID: "a"}
	m2, cmd := m.sendInput()
	if cmd != nil {
		t.Error("empty input must not issue a send command")
	}
	if len(m2.messages) != 0 {
		t.Error("empty input must not append a message")
	}
	if m2.mode != ModeInsert {
		t.Errorf("mode = %v, want ModeInsert (stay composing on empty enter)", m2.mode)
	}
}

func TestBackToList_ReadChatLeftUnreadTab_CursorOnNextUnread(t *testing.T) {
	m := Model{
		mode: ModeList, tab: TabUnread, width: 80, height: 24,
		chats: []api.Chat{
			{ID: "a", Title: "A", Unread: 1},
			{ID: "b", Title: "B", Unread: 2},
		},
	}
	m, _ = m.openSelected()
	// Mark-read lands over WS while the chat is open; it leaves the Unread tab.
	m = m.applyChatRefreshed(api.Chat{ID: "a", Title: "A", Unread: 0})
	m = m.backToList()
	if m.chats[m.selected].ID != "b" {
		t.Errorf("selected = %s, want next unread chat b", m.chats[m.selected].ID)
	}
	if m.selectedVisibleChatPos(m.visibleChatIndexes()) < 0 {
		t.Error("selection must be visible in the current tab after returning")
	}
}

func TestBackToList_ChatStillVisible_CursorStays(t *testing.T) {
	m := Model{
		mode: ModeList, tab: TabInbox, width: 80, height: 24,
		chats: []api.Chat{
			{ID: "a", Title: "A", Unread: 1},
			{ID: "b", Title: "B"},
		},
	}
	m, _ = m.openSelected()
	m = m.applyChatRefreshed(api.Chat{ID: "a", Title: "A", Unread: 0})
	m = m.backToList()
	if m.chats[m.selected].ID != "a" {
		t.Errorf("selected = %s, want to stay on chat a", m.chats[m.selected].ID)
	}
}
