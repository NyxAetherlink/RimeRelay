package ui

import (
	"fmt"
	"io"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/taziksh/beeper-tui/internal/api"
)

func saveDownload(path string, att api.Attachment) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Base(strings.ReplaceAll(att.FileName, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || r == '/' {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ". ")
	if name == "" {
		name = "attachment"
	}
	if filepath.Ext(name) == "" {
		if exts, _ := mime.ExtensionsByType(att.MimeType); len(exts) > 0 {
			name += exts[0]
		}
	}
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	ext := filepath.Ext(name)
	for n := 0; ; n++ {
		candidate := name
		if n > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
		}
		dest := filepath.Join(dir, candidate)
		out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, src)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(dest)
			return "", err
		}
		return dest, nil
	}
}

type pickedFilesMsg struct {
	chatID string
	paths  []string
	err    error
}

func (m Model) pickFiles() (Model, tea.Cmd) {
	m.composeErr = nil
	dir, err := os.MkdirTemp("", "rimerelay-chooser-*")
	if err != nil {
		m.composeErr = err
		return m, nil
	}
	chatID := m.currentChatID
	chooser := filepath.Join(dir, "selection")
	return m, tea.ExecProcess(exec.Command("yazi", "--chooser-file", chooser), func(err error) tea.Msg {
		defer os.RemoveAll(dir)
		result := pickedFilesMsg{chatID: chatID}
		if err != nil {
			result.err = fmt.Errorf("yazi: %w", err)
			return result
		}
		data, err := os.ReadFile(chooser)
		if os.IsNotExist(err) {
			return result // closed without choosing anything
		}
		if err != nil {
			result.err = err
			return result
		}
		for path := range strings.SplitSeq(string(data), "\n") {
			if path == "" {
				continue
			}
			if !filepath.IsAbs(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 || !isMediaFile(path) {
				return pickedFilesMsg{chatID: chatID, err: fmt.Errorf("nothing attached: choose media files or PDFs only")}
			}
			result.paths = append(result.paths, path)
		}
		return result
	})
}
