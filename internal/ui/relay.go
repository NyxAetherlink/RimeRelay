package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func rrInk(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	rrIce   = rrInk("#88D8E5")
	rrMint  = rrInk("#94DCBD")
	rrLilac = rrInk("#BAA6F7")
	rrDim   = rrInk("#859AB4")
	rrSnow  = rrInk("#DFEAF6")
	rrRule  = rrInk("#435B76")
	rrBadge = rrInk("#101824").Background(lipgloss.Color("#88D8E5")).Bold(true)
)

func rrClean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}
func rrFit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "")
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}
func (m Model) roomy() bool { return m.height >= 16 && m.width >= 48 }
func (m Model) rail() int {
	if m.width < 78 || !m.roomy() || (m.mode == ModeList && !m.previewOn) || (m.mode != ModeList && m.focus) {
		return 0
	}
	return min(38, m.width/3)
}
func (m Model) threadWidth() int {
	if w := m.rail(); w > 0 {
		return m.width - w - 1
	}
	return m.width
}
func (m Model) relayTabs() []Tab {
	if m.llm == nil {
		return tabOrder[:len(tabOrder)-1]
	}
	return tabOrder
}
func (m Model) isMarked(i int) bool {
	return i == m.msgSelected || (m.visual && i >= min(m.anchor, m.msgSelected) && i <= max(m.anchor, m.msgSelected))
}
func (m Model) yankRelay() (Model, tea.Cmd) {
	var text []string
	for i, msg := range m.messages {
		if m.isMarked(i) && msg.Text != "" {
			text = append(text, msg.Text)
		}
	}
	m.visual = false
	if len(text) == 0 {
		m.mediaStatus = "No text selected"
		return m, nil
	}
	id := m.currentChatID
	return m, func() tea.Msg {
		c := exec.Command("wl-copy", "--type", "text/plain;charset=utf-8")
		c.Stdin = strings.NewReader(strings.Join(text, "\n"))
		return relayYank{id, c.Run()}
	}
}

type relayYank struct {
	chat string
	err  error
}

func (m Model) relayHeader() string {
	brand := rrLilac.Render("  ╱") + rrIce.Render("╲╱╲ ") + rrSnow.Bold(true).Render("RimeRelay")
	tabs := m.tabBar()
	if lipgloss.Width(tabs)+29 > m.width {
		tabs = rrIce.Bold(true).Render(m.tab.label())
	}
	state := ""
	if m.conn == connConnected {
		state = rrMint.Render("● Live  ")
	}
	if m.width < 36 {
		brand = ""
		state = ""
	} else {
		brand += "    "
	}
	return rrFit(brand+tabs, m.width-lipgloss.Width(state)) + state
}
func (m Model) relayFooter(status, keys string) string {
	mode, msg, _ := strings.Cut(status, "  ")
	if m.visual {
		mode = "VISUAL"
		keys = "j/k extend   y copy   Esc cancel"
	}
	badge := rrBadge
	if mode == "INSERT" {
		badge = badge.Background(lipgloss.Color("#BAA6F7"))
	}
	line := badge.Render(" "+mode+" ") + "  "
	if msg != "" {
		line += rrMint.Render(rrClean(msg)) + "   "
	}
	for _, hint := range strings.Split(keys, "   ") {
		key, action, _ := strings.Cut(hint, " ")
		if lipgloss.Width(line)+len(hint) > m.width {
			break
		}
		line += rrIce.Render(key) + rrDim.Render(" "+action+"   ")
	}
	return rrFit(line, m.width)
}
func (m Model) relayRows(w, h int) []string {
	indexes := m.visibleChatIndexes()
	rows := make([]string, 0, h)
	if len(indexes) == 0 {
		return []string{rrDim.Render("  No conversations")}
	}
	step := m.chatStride()
	start := m.offset
	if m.mode != ModeList {
		if pos := m.selectedVisibleChatPos(indexes); pos >= 0 {
			start = max(0, pos-h/step/2)
		}
	}
	for pos := start; pos < len(indexes) && len(rows)+step <= h; pos++ {
		i := indexes[pos]
		c := m.chats[i]
		selected := i == m.selected
		if m.mode != ModeList {
			selected = c.ID == m.currentChatID
		}
		edge := "  "
		name := rrSnow
		sub := rrDim
		if selected {
			edge = rrIce.Render("▌ ")
			name = rrIce.Bold(true)
			sub = rrSnow
		}
		count := ""
		if c.Unread > 0 {
			count = fmt.Sprintf("● %d", c.Unread)
		} else if c.MarkedUnread {
			count = "●"
		} else if c.Pinned {
			count = "◆"
		}
		title := rrClean(c.Title)
		if title == "" {
			title = rrClean(c.Network)
		}
		prefix := edge + networkGlyph(c.Network) + "  "
		stamp := ""
		if step > 1 && !c.LastActive.IsZero() {
			local := c.LastActive.Local()
			stamp = local.Format("02 Jan")
			if sameDay(local, time.Now()) {
				stamp = local.Format("15:04")
			}
		}
		if step == 1 {
			stamp = count
		}
		labelWidth := max(1, w-7-lipgloss.Width(stamp))
		if selected {
			tint := lipgloss.Color("#203B52")
			name = name.Background(tint)
			sub = sub.Background(tint)
		}
		rows = append(rows, prefix+name.Render(rrFit(truncate(title, labelWidth), labelWidth))+" "+rrDim.Render(stamp))
		if step > 1 {
			summary := rrClean(c.Preview)
			if summary == "" {
				summary = rrClean(c.Network)
			} else if c.LastFromMe {
				summary = "You: " + summary
			}
			space := max(1, w-7-lipgloss.Width(count))
			rows = append(rows, edge+"   "+sub.Render(rrFit(truncate(summary, space), space))+" "+rrMint.Bold(true).Render(count))
		}
		if step == 3 {
			rows = append(rows, "")
		}
	}
	return rows
}
func (m Model) relayFrame(body []string, footer string) string {
	h := max(1, m.height-2)
	w := m.rail()
	var left []string
	if m.roomy() {
		h -= 2
	}
	if w > 0 {
		left = m.relayRows(w, h)
	}
	lines := []string{m.relayHeader()}
	if m.roomy() {
		lines = append(lines, m.horizon(true))
	}
	for i := range h {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(body) {
			r = body[i]
		}
		if w > 0 {
			r = rrFit(l, w) + rrRule.Render("│") + r
		}
		lines = append(lines, ansi.Truncate(r, m.width, ""))
	}
	if m.roomy() {
		lines = append(lines, m.horizon(false))
	}
	lines = append(lines, footer)
	return strings.Join(lines, "\n")
}
func (m Model) renderList() string {
	if m.loadingChats {
		return m.relayHeader() + "\n\n  " + m.busyLabel("Loading chats…")
	}
	h := max(1, m.height-2)
	if m.roomy() {
		h -= 2
	}
	var body []string
	if m.rail() > 0 {
		body = m.previewLines(m.threadWidth(), h)
	} else {
		body = m.relayRows(m.width, h)
	}
	return m.relayFrame(body, m.relayFooter(m.statusBar(), "j/k move   l open   / search   [/] tabs   p preview   ? keys   Ctrl+p commands"))
}
func (m Model) renderConversation(images *[]tea.Image) string {
	title := rrClean(m.chatTitle(m.currentChatID))
	net := ""
	for _, c := range m.chats {
		if c.ID == m.currentChatID {
			net = rrClean(c.Network)
			break
		}
	}
	header := "  " + rrSnow.Bold(true).Render(title) + "   " + rrDim.Render(net)
	lines := []string{}
	if m.roomy() {
		position := ""
		if len(m.messages) > 0 {
			position = fmt.Sprintf("%d / %d", m.msgSelected+1, len(m.messages))
		}
		lines = append(lines, polarHeading(title, net, position, m.threadWidth()), "")
	}
	vr := m.visibleRows()
	var body []string
	switch {
	case m.convErr != nil:
		body = strings.Split(wrap("Error loading messages:\n"+rrClean(m.convErr.Error()), m.threadWidth()), "\n")
	case m.loadingMsgs:
		body = []string{"  " + m.busyLabel("Loading messages…")}
	case len(m.messages) == 0:
		body = []string{rrDim.Render("  No messages yet")}
	default:
		for i := m.msgOffset; i < len(m.messages) && len(body) < vr; i++ {
			body = append(body, m.messageRows(i, len(body), images)...)
		}
	}
	lines = append(lines, body[:min(vr, len(body))]...)
	for range vr - len(body) {
		lines = append(lines, "")
	}
	keys := "h inbox   i write   a attach   r react   v select   z focus   ? keys   : commands"
	compose := rrDim.Render("  Message " + truncate(title, m.threadWidth()-20) + "…")
	if m.msgSelected >= 0 && m.msgSelected < len(m.messages) && len(m.messages[m.msgSelected].Attachments) > 0 {
		keys = "Space play   f image   o open   s save   i write   h inbox   ? keys"
	}
	if m.mode == ModeInsert {
		draft := rrClean(m.composeChips() + m.input)
		available := m.threadWidth() - 6
		if m.roomy() {
			available -= 6
		}
		compose = "  > " + ansi.TruncateLeft(draft, max(0, lipgloss.Width(draft)-available), "…") + rrLilac.Render("█")
		keys = "Enter send   Ctrl+t files   Ctrl+v PNG   Esc cancel"
	}
	if m.mode == ModeReact {
		compose = m.reactPromptLine()
		keys = "Tab choose   Enter react   Esc cancel"
	}
	if m.roomy() {
		lines = append(lines, m.composerRows(compose)...)
	} else if m.mode != ModeConversation {
		lines = append(lines, compose)
	}
	footer := m.relayFooter(m.convStatusBar(), keys)
	if !m.roomy() {
		return strings.Replace(m.relayFrame(lines, footer), m.relayHeader(), ansi.Truncate(header, m.width, ""), 1)
	}
	return m.relayFrame(lines, footer)
}

func (m Model) previewLines(w, h int) []string {
	if m.selected >= len(m.chats) || m.selected < 0 || !m.tab.includes(m.chats[m.selected]) {
		return nil
	}
	c := m.chats[m.selected]
	lines := []string{polarHeading(rrClean(c.Title), rrClean(c.Network), "Preview", w), ""}
	if err := m.previewErr[c.ID]; err != nil {
		return append(lines, "  "+rrClean(err.Error()))
	}
	msgs, ok := m.previewCache[c.ID]
	if !ok {
		return append(lines, "  "+m.busyLabel("loading…"))
	}
	if len(msgs) == 0 {
		return append(lines, "  No messages yet")
	}
	// Use the reader's typography without triggering downloads or read receipts.
	m.messages = msgs
	m.msgSelected = -1
	m.currentChatID = c.ID
	m.visual = false
	m.msgOffset = 0
	var recent [][]string
	available := h - 2
	for i := len(msgs) - 1; i >= 0 && available > 0; i-- {
		msg := msgs[i]
		who := msg.SenderName
		ink := rrIce
		if msg.IsFromMe {
			who = "You"
			ink = rrLilac
		}
		text := msg.Text
		for _, a := range msg.Attachments {
			if text != "" {
				text += "\n"
			}
			text += "◇  " + a.Type + "  " + a.FileName
		}
		block := m.polarMessage(i, who, text, "--:--", "  ", " ", ink)
		if len(block) == 0 {
			continue
		}
		if !m.grouped(i + 1) {
			block = append(block, "")
		}
		if len(block) > available && len(recent) > 0 {
			break
		}
		recent = append(recent, block[:min(available, len(block))])
		available -= len(block)
	}
	for i := len(recent) - 1; i >= 0; i-- {
		lines = append(lines, recent[i]...)
	}
	return lines
}
