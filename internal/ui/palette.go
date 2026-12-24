package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type relayCommand struct {
	key, shortcut, label string
}

var listCommands = []relayCommand{
	{"enter", "Enter / l", "Open conversation"},
	{"p", "p", "Toggle preview"},
	{"/", "/", "Search"},
	{"a", "a", "Archive or unarchive chat"},
	{"[", "[", "Previous tab"},
	{"]", "] / Tab", "Next tab"},
	{"j", "j", "Next chat"},
	{"k", "k", "Previous chat"},
	{"gg", "gg", "First chat"},
	{"G", "G", "Last chat"},
	{"ctrl+u", "Ctrl+U", "Half page up"},
	{"ctrl+d", "Ctrl+D", "Half page down"},
}

var conversationCommands = []relayCommand{
	{"i", "i", "Compose message"},
	{"a", "a", "Attach files with Yazi"},
	{"r", "r", "React to message"},
	{"y", "y", "Yank message to clipboard"},
	{"z", "z", "Toggle focused reading"},
	{"v", "v", "Start visual selection"},
	{"o", "o", "Open attachment"},
	{"space", "Space", "Toggle media playback"},
	{"f", "f", "Open image viewer"},
	{"s", "s", "Save attachment"},
	{"h", "h", "Back to chat list"},
	{"j", "j", "Next message"},
	{"k", "k", "Previous message"},
	{"gg", "gg", "First message"},
	{"G", "G", "Last message"},
	{"ctrl+u", "Ctrl+U", "Half page up"},
	{"ctrl+d", "Ctrl+D", "Half page down"},
}

type relayPalette struct {
	help     bool
	query    string
	commands []relayCommand
	matches  []relayCommand
	cursor   int
}

func (m Model) paletteOpen() bool { return m.palette.commands != nil }

func (m Model) openPalette(help bool) (Model, tea.Cmd) {
	commands := listCommands
	if m.mode == ModeConversation {
		commands = conversationCommands
	}
	m.pendingG = false
	m.palette = relayPalette{help: help, commands: commands, matches: commands}
	return m, nil
}

func (p *relayPalette) filter(query string) {
	p.query, p.cursor = query, 0
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		p.matches = p.commands
		return
	}
	p.matches = make([]relayCommand, 0, len(p.commands))
next:
	for _, cmd := range p.commands {
		line := strings.ToLower(cmd.shortcut + " " + cmd.label)
		for _, word := range words {
			if !strings.Contains(line, word) {
				continue next
			}
		}
		p.matches = append(p.matches, cmd)
	}
}

func (m Model) paletteKey(key, text string) (Model, tea.Cmd) {
	p := &m.palette
	if p.help {
		switch key {
		case "j":
			key = "down"
		case "k":
			key = "up"
		case "q", "?":
			key = "esc"
		case "/", ":", "ctrl+p":
			p.help = false
			return m, nil
		}
	}
	n := len(p.matches)
	switch key {
	case "esc":
		m.palette = relayPalette{}
	case "down", "tab", "ctrl+n":
		if n > 0 {
			p.cursor = (p.cursor + 1) % n
		}
	case "up", "shift+tab", "ctrl+p":
		if n > 0 {
			p.cursor = (p.cursor + n - 1) % n
		}
	case "enter":
		if n > 0 {
			action := p.matches[p.cursor].key
			m.palette = relayPalette{}
			if action == "gg" {
				m.pendingG = true
				action = "g"
			}
			return m.handleKey(action)
		}
	case "backspace":
		if p.query != "" {
			_, size := utf8.DecodeLastRuneInString(p.query)
			p.filter(p.query[:len(p.query)-size])
		}
	case "ctrl+u":
		p.filter("")
	default:
		if text != "" {
			p.help = false
			p.filter(p.query + text)
		}
	}
	return m, nil
}

func (m Model) renderPalette() string {
	if m.width < 1 || m.height < 1 {
		return ""
	}
	p := m.palette
	ice := lipgloss.NewStyle().Foreground(lipgloss.Color("#88D8E5")).Bold(true)
	key := lipgloss.NewStyle().Foreground(lipgloss.Color("#BAA6F7"))
	focus := lipgloss.NewStyle().Foreground(lipgloss.Color("#94DCBD")).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#859AB4"))
	label := lipgloss.NewStyle().Foreground(lipgloss.Color("#DFEAF6"))

	framed := m.width >= 62 && m.height >= 12
	width := min(m.width, 54)
	height := m.height
	if framed {
		height -= 4
	}
	var lines []string
	add := func(line string) { lines = append(lines, ansi.Truncate(line, width, "…")) }
	title, context := "Commands", "Chats"
	if p.help {
		title = "Shortcuts"
	}
	if m.mode == ModeConversation {
		context = "Conversation"
	}
	n := len(p.matches)
	if m.height >= 3 {
		heading := ice.Render(title) + muted.Render("  /  "+context)
		count := fmt.Sprintf("%d/%d", min(p.cursor+1, n), n)
		if gap := width - lipgloss.Width(heading) - len(count); gap > 0 {
			heading += strings.Repeat(" ", gap) + muted.Render(count)
		}
		add(heading)
	}
	if !p.help && m.height >= 2 {
		query := p.query
		if excess := lipgloss.Width(query) - max(0, width-3); excess > 0 {
			query = ansi.TruncateLeft(query, excess, "")
		}
		prompt := ice.Render(": ") + label.Render(query) + focus.Render("▏")
		if p.query == "" {
			prompt += muted.Render("Filter commands")
		}
		add(prompt)
	}
	credit := p.help && height >= 8 && width >= 47
	if credit {
		height -= 2
	}
	footer := height-len(lines) >= 2
	rows := height - len(lines)
	if footer {
		rows--
	}
	start := max(0, min(p.cursor-rows/2, n-rows))
	if n == 0 {
		add(muted.Render("No matches. Ctrl+U clears the filter."))
	}
	for i := start; i < min(n, start+rows); i++ {
		cmd := p.matches[i]
		prefix, style := "  ", label
		if i == p.cursor {
			prefix, style = focus.Render("› "), focus
		}
		shortcut := fmt.Sprintf("%-11s", cmd.shortcut)
		if width < 32 {
			shortcut = strings.Split(cmd.shortcut, " ")[0] + " "
		}
		add(prefix + key.Render(shortcut) + style.Render(cmd.label))
	}
	if footer {
		hint := "↑↓ move   Enter run   Esc close"
		if p.help {
			hint = "j/k move   / filter   Enter run   Esc close"
		}
		add(muted.Render(hint))
	}
	if credit {
		add("")
		add(muted.Render("Based on beeper-tui by ") + ice.Render("Tazik Shahjahan") + muted.Render(" · MIT"))
	}
	box := lipgloss.NewStyle().Width(width)
	if framed {
		box = box.Width(width+6).Padding(1, 2).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#548297"))
	}
	body := box.Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, body)
}
