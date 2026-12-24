package ui

import (
	"context"
	"fmt"
	"io"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/taziksh/beeper-tui/internal/api"
)

type mediaActionMsg struct {
	chatID string
	kind   string
	path   string
	err    error
}

func (m Model) playMedia() (Model, tea.Cmd) { return m.fetchMedia("play") }
func (m Model) viewImage() (Model, tea.Cmd) { return m.fetchMedia("image") }
func (m Model) saveMedia() (Model, tea.Cmd) { return m.fetchMedia("save") }

func mediaKind(att api.Attachment) string {
	if att.IsVoiceNote {
		return "audio"
	}
	switch att.Type {
	case "img":
		return "image"
	case "audio", "video":
		return att.Type
	}
	t := att.MimeType
	if t == "" || t == "application/octet-stream" {
		t = mime.TypeByExtension(filepath.Ext(att.FileName))
	}
	kind, _, _ := strings.Cut(t, "/")
	return strings.ToLower(kind)
}

func (m Model) fetchMedia(action string) (Model, tea.Cmd) {
	m.mediaErr, m.mediaStatus = nil, ""
	msg := m.cursorMessage()
	if msg == nil || len(msg.Attachments) == 0 {
		m.mediaErr = fmt.Errorf("no attachment on this message")
		return m, nil
	}
	for _, att := range msg.Attachments {
		kind := mediaKind(att)
		switch action {
		case "save":
			kind = "save"
		case "play":
			if kind != "audio" && kind != "video" {
				continue
			}
		case "image":
			if kind != "image" {
				continue
			}
		}
		client, chatID := m.client, m.currentChatID
		m.mediaStatus = "Downloading attachment…"
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			start := time.Now()
			path, err := client.DownloadAsset(ctx, assetURL(att))
			logAPIResult("media download", start, err)
			if err == nil {
				if info, statErr := os.Stat(path); statErr != nil {
					err = statErr
				} else if !info.Mode().IsRegular() {
					err = fmt.Errorf("attachment is not a regular file")
				} else if kind == "save" {
					path, err = saveDownload(path, att)
				}
			}
			return mediaActionMsg{chatID: chatID, kind: kind, path: path, err: err}
		}
	}
	if action == "image" {
		m.mediaErr = fmt.Errorf("no image on this message")
	} else {
		m.mediaErr = fmt.Errorf("no audio or video on this message")
	}
	return m, nil
}

func (m Model) updateMediaAction(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pickedFilesMsg:
		if m.mode == ModeInsert && msg.chatID == m.currentChatID {
			m.composeErr = msg.err
			m.composeAtts = append(m.composeAtts, msg.paths...)
		}
		return m, nil, true
	case mediaActionMsg:
		if msg.chatID != m.currentChatID {
			return m, nil, true
		}
		m.mediaErr, m.mediaStatus = msg.err, ""
		if msg.err != nil || msg.kind == "" {
			return m, nil, true
		}
		if msg.kind == "save" {
			m.mediaStatus = "Saved to ~/Downloads/" + filepath.Base(msg.path)
			return m, nil, true
		}
		// Don't interrupt a draft or another screen after a slow download.
		if m.mode != ModeConversation {
			return m, nil, true
		}
		cmd := tea.Exec(&mediaPlayer{kind: msg.kind, path: msg.path}, func(err error) tea.Msg {
			return mediaActionMsg{chatID: msg.chatID, err: err}
		})
		return m, cmd, true
	}
	return m, nil, false
}

// Run in a separate screen so private images don't remain in shell scrollback.
type mediaPlayer struct {
	kind, path     string
	in             io.Reader
	out, errOutput io.Writer
}

func (p *mediaPlayer) SetStdin(r io.Reader)  { p.in = r }
func (p *mediaPlayer) SetStdout(w io.Writer) { p.out = w }
func (p *mediaPlayer) SetStderr(w io.Writer) { p.errOutput = w }

func (p *mediaPlayer) run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = p.in, p.out, p.errOutput
	return cmd.Run()
}

func (p *mediaPlayer) Run() error {
	fmt.Fprint(p.out, "\x1b[?1049h\x1b[2J\x1b[H")
	defer fmt.Fprint(p.out, "\x1b[?1049l")
	if p.kind == "image" && (os.Getenv("TERM_PROGRAM") == "WezTerm" || os.Getenv("WEZTERM_PANE") != "") {
		fmt.Fprintln(p.out, "RimeRelay  ·  Enter to return")
		if err := p.run("wezterm", "imgcat", "--width", "95%", "--height", "85%", "--hold", "--", p.path); err == nil {
			return nil
		}
	}
	// Never dispatch an untrusted image to an arbitrary desktop file handler.
	args := []string{"--no-config", "--no-ytdl", "--no-access-references", "--no-autoload-files", "--input-terminal=yes"}
	switch p.kind {
	case "image":
		args = append(args, "--image-display-duration=inf", "--loop-file=inf")
		fmt.Fprintln(p.out, "RimeRelay  ·  q to return")
	case "audio":
		args = append(args, "--no-video", "--term-osd=force", "--term-osd-bar")
	case "video":
		args = append(args, "--force-window=yes")
	}
	if p.kind != "image" {
		fmt.Fprintln(p.out, "RimeRelay  ·  Space pause  ·  ←/→ seek  ·  9/0 volume  ·  q return")
	}
	if err := p.run("mpv", append(args, "--", p.path)...); err != nil {
		return fmt.Errorf("mpv %s: %w", p.kind, err)
	}
	return nil
}
