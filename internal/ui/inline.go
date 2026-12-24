package ui

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"

	tea "charm.land/bubbletea/v2"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Keep only a bounded thumbnail. The full asset stays in Beeper's cache for f.
func decodeThumbnail(f io.ReadSeeker) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24000000/cfg.Height {
		return nil, fmt.Errorf("image exceeds preview limit")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	scale := min(1.0, 840.0/float64(cfg.Width), 540.0/float64(cfg.Height))
	if scale == 1 {
		return src, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst, nil
}

func (m Model) imageBox(pic image.Image, row int) tea.Image {
	width := max(1, min(previewMaxCols, m.threadWidth()-9))
	limit := max(1, min(previewMaxRows, m.visibleRows()-5))
	cols, rows := m.imageSupport.ImageSize(pic, width, 0)
	if rows > limit {
		cols, rows = m.imageSupport.ImageSize(pic, 0, limit)
	}
	top := 1
	if m.roomy() {
		top = 4
	}
	left := m.width - m.threadWidth() + len(attIndent)
	clip := image.Rect(left, top, m.width, top+m.visibleRows())
	return tea.Image{Image: pic, X: left, Y: top + row, Width: max(1, min(cols, width)), Height: max(1, min(rows, limit)), Clip: &clip}
}
