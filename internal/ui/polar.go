package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m Model) chatStride() int {
	if !m.roomy() {
		return 1
	}
	if m.height >= 22 {
		return 3
	}
	return 2
}

func polarHeading(title, network, detail string, w int) string {
	right := rrDim.Render(detail + "  ")
	if network != "" {
		right = networkGlyph(network) + " " + rrIce.Render(network) + "   " + right
	}
	if lipgloss.Width(right) > w/2 {
		right = rrDim.Render(detail + "  ")
	}
	return rrFit("   "+rrSnow.Bold(true).Render(truncate(title, w-lipgloss.Width(right)-5)), w-lipgloss.Width(right)) + right
}

func (m Model) horizon(top bool) string {
	w := m.rail()
	rule := strings.Repeat("─", m.width)
	if w > 0 {
		join := "┴"
		if top {
			join = "┬"
		}
		rule = strings.Repeat("─", w) + join + strings.Repeat("─", m.width-w-1)
	}
	if top {
		return m.skyLine(rule)
	}
	return rrRule.Render(rule)
}

// Only join adjacent messages when both sides have reliable sender and time information.
func (m Model) grouped(i int) bool {
	if i <= 0 || i >= len(m.messages) {
		return false
	}
	a, b := m.messages[i-1], m.messages[i]
	gap := b.Timestamp.Sub(a.Timestamp)
	return a.IsFromMe == b.IsFromMe && (a.IsFromMe || (a.SenderName != "" && a.SenderName == b.SenderName)) && a.IsUnread == b.IsUnread && !a.Timestamp.IsZero() && gap >= 0 && gap < 4*time.Minute && sameDay(a.Timestamp.Local(), b.Timestamp.Local())
}

func (m Model) polarMessage(i int, who, line, ts, prefix, marker string, ink lipgloss.Style) []string {
	msg := m.messages[i]
	w := m.threadWidth()
	lines := make([]string, 0, 4)
	if !msg.Timestamp.IsZero() {
		local := msg.Timestamp.Local()
		ts = local.Format("15:04")
		if i == 0 || !sameDay(local, m.messages[i-1].Timestamp.Local()) {
			date := local.Format("Mon, 2 Jan 2006")
			if sameDay(local, time.Now()) {
				date = "Today"
			}
			lines = append(lines, rrDim.Render("   ──  "+date+"  ")+rrRule.Render(strings.Repeat("─", max(0, w-11-len(date)))))
		}
	}
	if who == "" {
		who = m.chatTitle(msg.ChatID)
	}
	pad := "    "
	if msg.IsFromMe {
		pad += strings.Repeat(" ", min(10, w/8))
	}
	if !m.grouped(i) {
		lines = append(lines, prefix+marker+pad[3:]+ink.Bold(true).Render(truncate(rrClean(who), min(28, w/2)))+rrDim.Render("   "+ts))
	}
	if line != "" {
		width := min(76, w-len(pad)-4)
		rail := rrRule.Render("│ ")
		if msg.IsFromMe {
			rail = rrLilac.Render("│ ")
		}
		if m.isMarked(i) {
			rail = ink.Render("▌ ")
		}
		for _, paragraph := range strings.Split(line, "\n") {
			text := ansi.Hardwrap(ansi.Wordwrap(rrClean(paragraph), width, ""), width, true)
			for _, part := range strings.Split(text, "\n") {
				lines = append(lines, pad[:len(pad)-2]+rail+rrSnow.Render(part))
			}
		}
	}
	return lines
}

func (m Model) composerRows(text string) []string {
	w := m.threadWidth() - 4
	ink := rrRule
	hint := " i  Write "
	switch m.mode {
	case ModeReact:
		ink = rrMint
		hint = " React "
	case ModeInsert:
		ink = rrLilac
		hint = " Compose "
	}
	if n := len(m.composeAtts); n > 0 && m.mode == ModeInsert {
		hint = fmt.Sprintf(" Compose · %d attached ", n)
	}
	return []string{ink.Render("  ╭─" + hint + strings.Repeat("─", max(0, w-3-lipgloss.Width(hint))) + "╮"), ink.Render("  │") + rrFit(text, w-2) + ink.Render("│"), ink.Render("  ╰" + strings.Repeat("─", w-2) + "╯")}
}
