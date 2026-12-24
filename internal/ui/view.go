package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/taziksh/beeper-tui/internal/api"
)

func (m Model) View() tea.View {
	var v tea.View
	if m.err == nil && !m.paletteOpen() && (m.mode == ModeConversation || m.mode == ModeInsert || m.mode == ModeReact) {
		v.Content = m.renderConversation(&v.Images)
	} else {
		v.Content = m.render()
	}
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	if debugLog != nil {
		defer logSlow("render", time.Now())
	}
	if m.err != nil {
		return m.renderOnboarding()
	}
	if m.paletteOpen() {
		return m.renderPalette()
	}
	switch m.mode {
	case ModeConversation, ModeInsert, ModeReact:
		return m.renderConversation(nil)
	case ModeSearch:
		return m.renderSearch()
	case ModeChat, ModeChatInsert:
		return m.renderChat()
	default:
		return m.renderList()
	}
}

func (m Model) statusBar() string {
	if m.archiveErr != nil {
		return fmt.Sprintf("NORMAL  archive failed: %v", m.archiveErr)
	}
	if m.archivingChatID != "" {
		return "NORMAL  working…"
	}
	return normalBar(m.connStatus())
}

// normalBar renders the resting status line: just the mode, plus connection
// state when it is not healthy. Keys live in the README, not the bar.
func normalBar(conn string) string {
	conn = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(conn), "·"))
	if conn == "" {
		return "NORMAL"
	}
	return "NORMAL  " + conn
}

// renderOnboarding is the full-screen state when the chat list cannot load,
// pointing at the Desktop API setup steps instead of trapping the user in a
// bare error.
func (m Model) renderOnboarding() string {
	var b strings.Builder
	b.WriteString("Can't reach Beeper Desktop.\n\n")
	b.WriteString("  1. Open Beeper Desktop and keep it running\n")
	b.WriteString("  2. Settings → Developers → enable the Desktop API\n")
	b.WriteString("  3. export BEEPER_ACCESS_TOKEN=<your token>\n\n")
	b.WriteString(wrap(fmt.Sprintf("Error: %v", m.err), m.width) + "\n\n")
	b.WriteString("r retry · ctrl+c quit\n")
	return b.String()
}

func (m Model) renderSearch() string {
	var b strings.Builder
	b.WriteString(rrIce.Bold(true).Render("  SEARCH /") + rrClean(m.searchQuery) + "█\n")
	if m.searchErr != nil {
		b.WriteString(wrap(fmt.Sprintf("Error searching messages: %v", m.searchErr), m.width) + "\n")
		b.WriteString(m.searchStatusBar())
		return b.String()
	}
	if m.searchLoading {
		b.WriteString("Searching messages…\n")
		b.WriteString(m.searchStatusBar())
		return b.String()
	}
	vr := m.visibleRows()
	rows := 0
	for i := m.searchOffset; i < len(m.searchResults) && rows < vr; i++ {
		result := m.searchResults[i]
		msg := result.Message
		prefix := "  "
		if i == m.searchSelected {
			prefix = "> "
		}
		who := msg.SenderName
		if msg.IsFromMe {
			who = "You"
		}
		line := fmt.Sprintf("%s[%s] %-12s %s",
			prefix,
			truncate(m.chatTitle(msg.ChatID), 18),
			truncate(who, 12),
			msg.Text,
		)
		line = truncate(rrClean(line), m.width)
		if i == m.searchSelected {
			line = rrIce.Bold(true).Render(line)
		}
		b.WriteString(line + "\n")
		rows++
	}
	if strings.TrimSpace(m.searchQuery) == "" {
		b.WriteString("Type to search messages\n")
	} else if len(m.searchResults) == 0 {
		b.WriteString("No matching messages\n")
	}
	b.WriteString(m.searchStatusBar())
	return b.String()
}

func (m Model) searchStatusBar() string {
	return "SEARCH  type query · enter open chat · esc clear"
}

func (m Model) chatTitle(id string) string {
	for _, c := range m.chats {
		if c.ID == id {
			return c.Title
		}
	}
	return id
}

// messageBlock renders one message as its full set of lines: the main row,
// then attachment rows (inline previews, media labels, voice transcriptions).
// msgLines and the scroll math count these same lines, so heights stay in
// sync with what renders.
func (m Model) messageBlock(i int) []string {
	return m.messageRows(i, 0, nil)
}

func (m Model) messageRows(i, row int, images *[]tea.Image) []string {
	msg := m.messages[i]
	who := msg.SenderName
	if msg.IsFromMe {
		who = "You"
	}
	ts := formatMessageTime(msg.Timestamp, time.Now())
	marker := readGlyph
	if msg.IsUnread {
		marker = accentStyle.Render(msgMarker)
	}
	prefix := "  "
	if m.isMarked(i) {
		prefix = rrIce.Render("▌ ")
	}
	name := rrIce
	if msg.IsFromMe {
		name = rrLilac
	}
	line := msg.Text
	if r := formatReactions(msg.Reactions, m.selfUserID()); r != "" {
		line += "  " + r
	}
	if f, ok := m.failedSends[msg.ID]; ok {
		line += "  ! send failed: " + f.reason + " · R retry"
	}
	header := prefix + marker + " " + name.Bold(true).Render(truncate(rrClean(who), 22)) + "  " + rrDim.Render(ts)
	lines := []string{header}
	if m.roomy() {
		lines = m.polarMessage(i, who, line, ts, prefix, marker, name)
	} else {
		if m.width > 8 {
			text := ansi.Hardwrap(ansi.Wordwrap(rrClean(line), m.width-2, ""), m.width-2, true)
			if lipgloss.Width(header)+2+lipgloss.Width(text) <= m.width && !strings.Contains(text, "\n") {
				lines[0] += "  " + text
			} else if text != "" {
				for _, part := range strings.Split(text, "\n") {
					lines = append(lines, "  "+part)
				}
			}
		} else {
			lines[0] += "  " + rrClean(line)
		}
	}
	gutter := attIndent
	if m.isMarked(i) {
		gutter = "    " + rrIce.Render("▌") + " "
	}
	for _, att := range msg.Attachments {
		if previewable(att) {
			if pic := m.mediaPreviews[previewKey(msg, att)].pic; pic != nil {
				box := m.imageBox(pic, row+len(lines))
				if images != nil && box.Y < box.Clip.Max.Y {
					*images = append(*images, box)
				}
				for range box.Height {
					lines = append(lines, gutter)
				}
			}
		}
		for _, l := range m.attachmentLines(msg, att) {
			lines = append(lines, gutter+strings.TrimPrefix(l, attIndent))
		}
	}
	if m.roomy() && !m.grouped(i+1) {
		lines = append(lines, "")
	}
	return lines
}

// msgLines is the on-screen height of one message.
func (m Model) msgLines(i int) int {
	return len(m.messageBlock(i))
}

const attIndent = "      "

// attachmentLines renders one attachment under its message: a half-block
// preview plus label for images, a label with duration for audio and video,
// and the transcription line for voice notes.
func (m Model) attachmentLines(msg api.Message, att api.Attachment) []string {
	name := rrClean(att.FileName)
	size := formatBytes(att.FileSize)
	label := strings.Join(nonEmpty(name, size), " · ")
	switch {
	case att.IsVoiceNote:
		duration := ""
		if att.Duration > 0 {
			duration = " " + formatDuration(att.Duration)
		}
		lines := []string{attIndent + rrMint.Render("▶  voice note"+duration) + rrDim.Render("   Space play")}
		if att.Transcription != "" {
			lines = append(lines, attIndent+"“"+rrClean(att.Transcription)+"”")
		}
		return lines
	case att.Type == "audio":
		return []string{attIndent + strings.Join(nonEmpty("🎵 audio "+formatDuration(att.Duration), label), " · ")}
	case att.Type == "video":
		return []string{attIndent + strings.Join(nonEmpty("🎬 video "+formatDuration(att.Duration), label, "o: open"), " · ")}
	case previewable(att):
		caption := strings.Join(nonEmpty(rrIce.Render("◇"), label, rrDim.Render(" f: expand  o: open")), " ")
		pv, ok := m.mediaPreviews[previewKey(msg, att)]
		switch {
		case ok && pv.pic != nil:
			return []string{attIndent + caption}
		case ok && pv.err != nil:
			return []string{attIndent + caption + " · preview unavailable"}
		default:
			return []string{attIndent + m.busyLabel("loading…") + "  " + caption}
		}
	default:
		return []string{attIndent + strings.Join(nonEmpty("📎", label, "o: open"), " ")}
	}
}

// nonEmpty drops empty strings so separators don't double up.
func nonEmpty(parts ...string) []string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// composeChips labels the draft's pending attachments, Claude Code style:
// "[image #1] [video #2] ".
func (m Model) composeChips() string {
	if len(m.composeAtts) == 0 {
		return ""
	}
	var b strings.Builder
	for i, path := range m.composeAtts {
		fmt.Fprintf(&b, "[%s #%d] ", chipKind(path), i+1)
	}
	return b.String()
}

func chipKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".webm":
		return "video"
	case ".m4a", ".mp3", ".ogg", ".wav":
		return "audio"
	case ".pdf":
		return "file"
	default:
		return "image"
	}
}

// reactPromptLine shows the numbered quick-pick slots, the free-typed query,
// and its fuzzy-search matches with the tab-selected one bracketed.
func (m Model) reactPromptLine() string {
	if m.reactInput == "" {
		parts := make([]string, 0, maxReactSlots)
		for i, k := range m.reactSlots() {
			parts = append(parts, fmt.Sprintf("%d %s", i+1, k))
		}
		return "react: " + strings.Join(parts, "  ") + " · █"
	}
	line := "  " + m.reactInput + "█"
	cands := emojiCandidates(m.reactInput, maxEmojiCandidates)
	if len(cands) == 0 {
		return line
	}
	sel := m.reactCandIdx % len(cands)
	marked := make([]string, len(cands))
	for i, c := range cands {
		if i == sel {
			marked[i] = "[" + c + "]"
		} else {
			marked[i] = c
		}
	}
	return line + " → " + strings.Join(marked, " ")
}

// formatReactions aggregates reactions into a compact suffix like "👍 2*  ❤️ 1",
// in order of first appearance. The trailing * marks a reaction that includes
// the user's own (selfID). Non-emoji keys render as a bracketed shortcode,
// e.g. "[smiling-face] 1". Returns "" when there are no reactions.
func formatReactions(reactions []api.Reaction, selfID string) string {
	if len(reactions) == 0 {
		return ""
	}
	counts := make(map[string]int, len(reactions))
	mine := make(map[string]bool, len(reactions))
	order := make([]string, 0, len(reactions))
	for _, r := range reactions {
		key := r.Key
		if !r.Emoji {
			key = "[" + key + "]"
		}
		if counts[key] == 0 {
			order = append(order, key)
		}
		counts[key]++
		if selfID != "" && r.ParticipantID == selfID {
			mine[key] = true
		}
	}
	parts := make([]string, 0, len(order))
	for _, key := range order {
		own := ""
		if mine[key] {
			own = "*"
		}
		parts = append(parts, fmt.Sprintf("%s %d%s", key, counts[key], own))
	}
	return strings.Join(parts, "  ")
}

func formatMessageTime(ts, now time.Time) string {
	if ts.IsZero() {
		return "--:--"
	}
	local := ts.In(now.Location())
	today := now.Local()
	if sameDay(local, today) {
		return local.Format("15:04")
	}
	if local.Year() == today.Year() {
		return local.Format("Jan 2 15:04")
	}
	return local.Format("2006-01-02 15:04")
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func (m Model) convStatusBar() string {
	if m.mode == ModeInsert {
		if m.composeErr != nil {
			return fmt.Sprintf("INSERT  %v · enter send · esc cancel", m.composeErr)
		}
		return "INSERT"
	}
	if m.mode == ModeReact {
		return "REACT"
	}
	if m.archiveErr != nil {
		return fmt.Sprintf("NORMAL  archive failed: %v", m.archiveErr)
	}
	if m.reactErr != nil {
		return fmt.Sprintf("NORMAL  react failed: %v", m.reactErr)
	}
	if m.mediaErr != nil {
		return fmt.Sprintf("NORMAL  media: %v", m.mediaErr)
	}
	if m.mediaStatus != "" {
		return "NORMAL  " + m.mediaStatus
	}
	if m.archivingChatID != "" {
		return "NORMAL  archiving…"
	}
	return normalBar(m.connStatus())
}

// wrap word-wraps s to width w so long errors stay fully readable instead of
// being truncated by the terminal edge. Width 0 (before the first WindowSizeMsg)
// returns the text unwrapped.
func wrap(s string, w int) string {
	if w <= 0 {
		return s
	}
	return lipgloss.NewStyle().Width(w).Render(s)
}

func truncate(s string, n int) string {
	return ansi.Truncate(s, max(0, n), "…")
}

// tabBar renders the tab row, bracketing the active tab and badging Unread and
// Mentions with their counts.
func (m Model) tabBar() string {
	parts := make([]string, 0, len(tabOrder))
	for _, t := range m.relayTabs() {
		text := t.label()
		if t == TabUnread || t == TabMentions {
			if n := t.count(m.chats); n > 0 {
				text = fmt.Sprintf("%s·%d", text, n)
			}
		}
		style := lipgloss.NewStyle()
		if t == m.tab {
			style = rrBadge
			text = " " + text + " "
		} else {
			style = rrDim
		}
		parts = append(parts, style.Render(text))
	}
	return strings.Join(parts, "  ")
}
