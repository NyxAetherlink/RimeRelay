package ui

import (
	"context"
	"fmt"
	"image"
	"io"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/taziksh/beeper-tui/internal/api"
)

// Preview geometry. Width also adapts down to the terminal at load time.
const (
	previewMaxCols = 58
	previewMaxRows = 16
)

type mediaPreview struct {
	pic image.Image
	err error
}

type mediaPreviewMsg struct {
	key string
	pic image.Image
	err error
}

type openResultMsg struct{ err error }

// previewKey identifies an attachment across refetches of the same message.
func previewKey(msg api.Message, att api.Attachment) string {
	if att.ID != "" {
		return att.ID
	}
	if att.SrcURL != "" {
		return att.SrcURL
	}
	return msg.ID
}

func previewable(att api.Attachment) bool {
	return att.Type == "img" || att.Type == "image" || strings.HasPrefix(att.MimeType, "image/")
}

// assetURL is what we hand to DownloadAsset: the mxc ID when present, else
// the source URL.
func assetURL(att api.Attachment) string {
	if att.ID != "" {
		return att.ID
	}
	return att.SrcURL
}

// Limit both the lifetime of decoded images and concurrent decodes. Each
// completion frees a slot for another picture in the visible conversation.
func (m *Model) loadPreviewsCmd() tea.Cmd {
	if m.mode != ModeConversation && m.mode != ModeInsert && m.mode != ModeReact {
		m.mediaPreviews = nil
		return nil
	}
	if m.client == nil || m.loadingMsgs {
		return nil
	}
	var wanted map[string]string
	var order []string
	for i, remaining := m.msgOffset, m.visibleRows(); i < len(m.messages) && remaining > 0; i++ {
		msg := m.messages[i]
		for _, att := range msg.Attachments {
			if !previewable(att) {
				continue
			}
			if wanted == nil {
				wanted = make(map[string]string)
			}
			key := previewKey(msg, att)
			if _, ok := wanted[key]; !ok {
				order = append(order, key)
			}
			wanted[key] = assetURL(att)
		}
		remaining -= m.msgLines(i)
	}
	for key := range m.mediaPreviews {
		if _, ok := wanted[key]; !ok {
			delete(m.mediaPreviews, key)
		}
	}
	var cmds []tea.Cmd
	for _, key := range order {
		if m.decoding >= 2 {
			break
		}
		if _, ok := m.mediaPreviews[key]; ok {
			continue
		}
		if m.mediaPreviews == nil {
			m.mediaPreviews = make(map[string]mediaPreview)
		}
		m.mediaPreviews[key] = mediaPreview{}
		m.decoding++
		cmds = append(cmds, m.loadPreviewCmd(key, wanted[key]))
	}
	return tea.Batch(cmds...)
}

func (m Model) loadPreviewCmd(key, src string) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		start := time.Now()
		path, err := client.DownloadAsset(ctx, src)
		logAPIResult("preview download", start, err)
		if err != nil {
			return mediaPreviewMsg{key: key, err: err}
		}
		f, err := os.Open(path)
		if err != nil {
			return mediaPreviewMsg{key: key, err: err}
		}
		defer f.Close()
		img, err := decodeThumbnail(f)
		return mediaPreviewMsg{key: key, pic: img, err: err}
	}
}

// openCursorAttachment downloads the first attachment of the message under
// the cursor and opens it with the OS default app.
func (m Model) openCursorAttachment() (Model, tea.Cmd) {
	m.mediaErr, m.mediaStatus = nil, ""
	msg := m.cursorMessage()
	if msg == nil || len(msg.Attachments) == 0 {
		return m, nil
	}
	att := msg.Attachments[0]
	client := m.client
	src := assetURL(att)
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		start := time.Now()
		path, err := client.DownloadAsset(ctx, src)
		logAPIResult("open download", start, err)
		if err != nil {
			return openResultMsg{err: err}
		}
		if runtime.GOOS == "linux" {
			return openResultMsg{err: exec.Command("xdg-open", path).Run()}
		}
		return openResultMsg{err: exec.Command("open", openablePath(path, att)).Run()}
	}
}

// openablePath gives a downloaded asset a file extension when the cache path
// has none. macOS `open` picks the app from the extension, so an
// extensionless file lands in an arbitrary default app. The file is copied
// into the temp dir under a private name derived from the attachment's
// filename or MIME type; with no usable extension the original path is
// returned unchanged.
func openablePath(path string, att api.Attachment) string {
	if filepath.Ext(path) != "" {
		return path
	}
	ext := filepath.Ext(att.FileName)
	if ext == "" {
		if exts, err := mime.ExtensionsByType(att.MimeType); err == nil && len(exts) > 0 {
			ext = exts[0]
		}
	}
	if ext == "" {
		return path
	}
	out, err := os.CreateTemp("", "rimerelay-open-*"+ext)
	if err != nil {
		return path
	}
	src, err := os.Open(path)
	if err == nil {
		_, err = io.Copy(out, src)
		src.Close()
	}
	if closeErr := out.Close(); err != nil || closeErr != nil {
		os.Remove(out.Name())
		return path
	}
	return out.Name()
}

// clipboardImageMsg carries the temp-file path of an image pasted with
// ctrl+v, or the path already on the clipboard when a file was copied in
// Finder.
type clipboardImageMsg struct {
	path string
	err  error
}

func pasteClipboardImageCmd() tea.Cmd {
	return func() tea.Msg {
		if runtime.GOOS == "linux" {
			f, err := os.CreateTemp("", "beeper-tui-paste-*.png")
			if err != nil {
				return clipboardImageMsg{err: err}
			}
			cmd := exec.Command("wl-paste", "--no-newline", "--type", "image/png")
			cmd.Stdout = f
			err = cmd.Run()
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				os.Remove(f.Name())
				return clipboardImageMsg{err: fmt.Errorf("cannot paste PNG; paste a media file path instead")}
			}
			return clipboardImageMsg{path: f.Name()}
		}
		path := filepath.Join(os.TempDir(), fmt.Sprintf("beeper-tui-paste-%d.png", time.Now().UnixNano()))
		script := fmt.Sprintf(`set f to open for access POSIX file %q with write permission
set eof of f to 0
write (the clipboard as «class PNGf») to f
close access f`, path)
		if err := exec.Command("osascript", "-e", script).Run(); err == nil {
			return clipboardImageMsg{path: path}
		}
		os.Remove(path)
		out, err := exec.Command("osascript", "-e",
			`POSIX path of (the clipboard as «class furl»)`).Output()
		if err != nil {
			return clipboardImageMsg{err: fmt.Errorf("no image on clipboard")}
		}
		p := strings.TrimSpace(string(out))
		if !isMediaFile(p) {
			return clipboardImageMsg{err: fmt.Errorf("clipboard file is not an image or video")}
		}
		return clipboardImageMsg{path: p}
	}
}

// mediaExts are the file extensions the composer accepts as attachments.
var mediaExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".heic": true, ".tiff": true, ".bmp": true,
	".mp4": true, ".mov": true, ".webm": true, ".m4a": true, ".mp3": true,
	".ogg": true, ".wav": true, ".pdf": true, ".opus": true, ".flac": true,
	".mkv": true, ".m4v": true, ".aac": true, ".avif": true, ".oga": true,
}

func isMediaFile(path string) bool {
	if !mediaExts[strings.ToLower(filepath.Ext(path))] {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// pastedFilePath recognizes a paste that is a single dragged-in file path,
// undoing the shell escaping terminals apply on drag and drop. Returns ""
// when the paste is ordinary text.
func pastedFilePath(content string) string {
	p := strings.TrimSpace(content)
	if strings.HasPrefix(p, "'") && strings.HasSuffix(p, "'") && len(p) > 1 {
		p = p[1 : len(p)-1]
	}
	p = strings.ReplaceAll(p, `\ `, " ")
	if !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "~/") {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		p = filepath.Join(home, p[2:])
	}
	if !isMediaFile(p) {
		return ""
	}
	return p
}

// sendAttachmentsCmd uploads each pending file and sends it, attaching the
// caption to the first. The first failure aborts the rest.
func (m Model) sendAttachmentsCmd(chatID, localID, caption string, paths []string) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		for i, path := range paths {
			text := ""
			if i == 0 {
				text = caption
			}
			start := time.Now()
			uploadID, err := client.UploadAsset(ctx, path)
			logAPIResult("asset upload", start, err)
			if err != nil {
				return sendResultMsg{localID: localID, text: text, atts: paths[i:], err: err}
			}
			start = time.Now()
			err = client.SendAttachment(ctx, chatID, text, uploadID)
			logAPIResult("attachment send", start, err)
			if err != nil {
				return sendResultMsg{localID: localID, text: text, atts: paths[i:], err: err}
			}
		}
		return sendResultMsg{localID: localID}
	}
}

// formatBytes renders a size as a compact human-readable string.
func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	case n > 0:
		return fmt.Sprintf("%d B", n)
	default:
		return ""
	}
}

// formatDuration renders seconds as m:ss.
func formatDuration(secs float64) string {
	total := int(secs + 0.5)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}
