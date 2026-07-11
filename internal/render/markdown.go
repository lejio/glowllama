package render

import (
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/glamour"
)

const defaultThrottle = 30 * time.Millisecond

// Markdown renders markdown to ANSI using Glamour, with streaming helpers.
type Markdown struct {
	renderer *glamour.TermRenderer
	mu       sync.Mutex
	last     time.Time
	throttle time.Duration
}

// Options configure a Markdown renderer.
type Options struct {
	Style    string // auto, dark, light, or a style name
	Width    int
	Throttle time.Duration
}

// New creates a Glamour-backed renderer.
func New(opts Options) (*Markdown, error) {
	style := opts.Style
	if style == "" || style == "auto" {
		style = "dark"
	}
	width := opts.Width
	if width <= 0 {
		width = 80
	}
	throttle := opts.Throttle
	if throttle <= 0 {
		throttle = defaultThrottle
	}

	r, err := glamour.NewTermRenderer(
		glamour.WithStylePath(style),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return nil, err
	}
	return &Markdown{
		renderer: r,
		throttle: throttle,
	}, nil
}

// Stabilize closes an open fenced code block so partial streams render cleanly.
func Stabilize(md string) string {
	if md == "" {
		return md
	}
	// Count fence openers that start a line (``` optional lang).
	count := 0
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			count++
		}
	}
	if count%2 == 1 {
		if !strings.HasSuffix(md, "\n") {
			md += "\n"
		}
		md += "```"
	}
	return md
}

// Render converts markdown to ANSI. Empty input returns empty string.
func (m *Markdown) Render(md string) (string, error) {
	if md == "" {
		return "", nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out, err := m.renderer.Render(Stabilize(md))
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\n"), nil
}

// RenderThrottled renders only if throttle elapsed since the last successful render.
// ok is false when the call was skipped due to throttling.
func (m *Markdown) RenderThrottled(md string) (out string, ok bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if !m.last.IsZero() && now.Sub(m.last) < m.throttle {
		return "", false, nil
	}
	if md == "" {
		m.last = now
		return "", true, nil
	}
	rendered, err := m.renderer.Render(Stabilize(md))
	if err != nil {
		return "", false, err
	}
	m.last = now
	return strings.TrimRight(rendered, "\n"), true, nil
}

// SetWidth rebuilds the underlying Glamour renderer with a new wrap width.
func (m *Markdown) SetWidth(style string, width int) error {
	if style == "" || style == "auto" {
		style = "dark"
	}
	if width <= 0 {
		width = 80
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStylePath(style),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.renderer = r
	return nil
}
