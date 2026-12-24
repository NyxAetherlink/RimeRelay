package ui

import (
	"math"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
)

const auroraFPS = 24

var glide = harmonica.NewSpring(harmonica.FPS(auroraFPS), 15, 0.86)
var sky = []lipgloss.Style{rrInk("#536A93"), rrLilac, rrInk("#91B4F1"), rrIce, rrMint, rrIce, rrInk("#688CAE")}

type aurora struct {
	enabled, running, spinning bool
	location, velocity, target float64
	spinner                    spinner.Model
}
type skyFrame time.Time

func newAurora() aurora {
	return aurora{enabled: os.Getenv("RIME_REDUCE_MOTION") != "1", spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(rrMint))}
}
func nextSky() tea.Cmd {
	return tea.Tick(time.Second/auroraFPS, func(t time.Time) tea.Msg { return skyFrame(t) })
}
func (m Model) busyLabel(label string) string {
	if !m.motion.enabled {
		return label
	}
	return m.motion.spinner.View() + " " + label
}
func (m Model) busy() bool {
	if m.err != nil || m.paletteOpen() {
		return false
	}
	if m.mode == ModeList {
		if m.loadingChats {
			return true
		}
		if m.rail() == 0 || m.selected < 0 || m.selected >= len(m.chats) || !m.tab.includes(m.chats[m.selected]) {
			return false
		}
		id := m.chats[m.selected].ID
		_, ok := m.previewCache[id]
		return !ok && m.previewErr[id] == nil
	}
	return (m.mode == ModeConversation || m.mode == ModeInsert || m.mode == ModeReact) && (m.loadingMsgs || m.decoding > 0)
}
func (m *Model) animate(previous Model) tea.Cmd {
	a := &m.motion
	if !a.enabled {
		return nil
	}
	var spin, move tea.Cmd
	if !a.spinning && m.busy() {
		a.spinning = true
		spin = a.spinner.Tick
	}
	if m.roomy() && (m.mode != previous.mode || m.tab != previous.tab || m.selected != previous.selected || m.msgSelected != previous.msgSelected || m.focus != previous.focus || previous.loadingChats && !m.loadingChats) {
		// The glow tracks progress through the inbox or thread, not wall time.
		index, total := m.msgSelected, len(m.messages)
		if m.mode == ModeList {
			index, total = m.selected, len(m.chats)
		}
		a.target = 0.1 + 0.8*float64(max(0, index))/float64(max(1, total-1))
		if m.mode != previous.mode || m.tab != previous.tab || m.focus != previous.focus {
			a.location = 0
		}
		if !a.running {
			a.running = true
			move = nextSky()
		}
	}
	return tea.Batch(spin, move)
}
func (m Model) skyLine(rule string) string {
	center := int(math.Round(m.motion.location * float64(m.width-1)))
	if !m.motion.enabled {
		center = m.rail()
	}
	runes := []rune(rule)
	start := max(0, center-6)
	end := min(len(runes), center+8)
	var b strings.Builder
	b.WriteString(rrRule.Render(string(runes[:start])))
	for i := start; i < end; i += 2 {
		b.WriteString(sky[(i-start)/2].Render(string(runes[i:min(i+2, end)])))
	}
	b.WriteString(rrRule.Render(string(runes[end:])))
	return b.String()
}
