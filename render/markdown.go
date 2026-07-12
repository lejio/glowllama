// Package render turns assistant markdown into terminal ANSI.
//
// Prose goes through Glamour; fenced code blocks are split out and drawn as
// full-width Chroma panels (see codepanel.go). Streaming UIs should prefer
// RenderThrottled (~30ms) so large models do not re-render on every token.
// Theme packs are YAML under the user themes directory; see THEME.md.
package render

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
)

// defaultThrottle matches AGENTS.md: re-render streaming markdown at most
// about every 30ms to keep CPU reasonable on large models.
const defaultThrottle = 30 * time.Millisecond

// Markdown renders markdown to ANSI using Glamour for prose and full-width
// Chroma panels for fenced code blocks. Methods are safe for concurrent use
// via an internal mutex (TUI stream + resize share one instance).
type Markdown struct {
	renderer *glamour.TermRenderer
	style    string
	width    int
	bg       string // code panel background (#RRGGBB)
	theme    string // Chroma style registry name
	styleCfg ansi.StyleConfig
	mu       sync.Mutex
	last     time.Time
	throttle time.Duration
}

// Options configure a Markdown renderer.
type Options struct {
	// Style is a registered theme name (dark, light, nord, …). Empty or "auto"
	// resolves to "dark".
	Style string
	// Width is the Glamour word-wrap / panel pad width in cells.
	Width int
	// Throttle is the minimum interval between successful RenderThrottled calls.
	// Zero or negative uses defaultThrottle.
	Throttle time.Duration
}

// New creates a Glamour-backed renderer for the given theme and wrap width.
// Themes must already be registered (CLI loads user themes before New).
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

	th := lookupTheme(style)
	r, err := newRenderer(style, width, th.StyleConfig)
	if err != nil {
		return nil, err
	}
	return &Markdown{
		renderer: r,
		style:    style,
		width:    width,
		bg:       th.CodeBG,
		theme:    th.ChromaName,
		styleCfg: th.StyleConfig,
		throttle: throttle,
	}, nil
}

func newRenderer(style string, width int, styleCfg ansi.StyleConfig) (*glamour.TermRenderer, error) {
	if !themeRegistered(style) {
		names := ThemeNames()
		if len(names) == 0 {
			return nil, fmt.Errorf("unknown theme %q (no themes loaded; check themes dir)", style)
		}
		return nil, fmt.Errorf("unknown theme %q (available: %s)", style, strings.Join(names, ", "))
	}
	return glamour.NewTermRenderer(
		glamour.WithWordWrap(width),
		glamour.WithChromaFormatter("terminal16m"),
		glamour.WithStyles(styleCfg),
	)
}

func stringPtr(s string) *string { return &s }

// applyCodeBackground paints the same panel BG onto Glamour's inline code and
// every Chroma token style so fenced blocks do not flash mismatched cells.
func applyCodeBackground(s *ansi.StyleConfig, bg string) {
	bgPtr := stringPtr(bg)
	s.CodeBlock.BackgroundColor = bgPtr
	s.Code.BackgroundColor = bgPtr
	if s.CodeBlock.Chroma == nil {
		return
	}
	c := *s.CodeBlock.Chroma
	setBG := func(p *ansi.StylePrimitive) {
		p.BackgroundColor = bgPtr
	}
	setBG(&c.Background)
	setBG(&c.Text)
	setBG(&c.Error)
	setBG(&c.Comment)
	setBG(&c.CommentPreproc)
	setBG(&c.Keyword)
	setBG(&c.KeywordReserved)
	setBG(&c.KeywordNamespace)
	setBG(&c.KeywordType)
	setBG(&c.Operator)
	setBG(&c.Punctuation)
	setBG(&c.Name)
	setBG(&c.NameBuiltin)
	setBG(&c.NameTag)
	setBG(&c.NameAttribute)
	setBG(&c.NameClass)
	setBG(&c.NameDecorator)
	setBG(&c.NameFunction)
	setBG(&c.LiteralNumber)
	setBG(&c.LiteralString)
	setBG(&c.LiteralStringEscape)
	setBG(&c.GenericDeleted)
	setBG(&c.GenericEmph)
	setBG(&c.GenericInserted)
	setBG(&c.GenericStrong)
	setBG(&c.GenericSubheading)
	s.CodeBlock.Chroma = &c
}

func enhancedDarkStyle() ansi.StyleConfig {
	s := styles.DarkStyleConfig
	applyCodeBackground(&s, codeBGDark)
	return s
}

func enhancedLightStyle() ansi.StyleConfig {
	s := styles.LightStyleConfig
	applyCodeBackground(&s, codeBGLight)
	return s
}

// Stabilize closes an open fenced code block so partial streams still parse as
// a fence. Without this, Glamour treats unterminated ``` as prose and the
// live preview flickers until the closing fence arrives.
func Stabilize(md string) string {
	if md == "" {
		return md
	}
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
	out, err := m.renderLocked(Stabilize(md))
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\n"), nil
}

// RenderThrottled renders only if throttle elapsed since the last successful render.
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
	rendered, err := m.renderLocked(Stabilize(md))
	if err != nil {
		return "", false, err
	}
	m.last = now
	return strings.TrimRight(rendered, "\n"), true, nil
}

// renderLocked splits fences from prose, renders each path separately, and
// joins with newlines. Caller must hold m.mu.
func (m *Markdown) renderLocked(md string) (string, error) {
	segs := splitMarkdown(md)
	if len(segs) == 0 {
		return "", nil
	}
	var b strings.Builder
	for i, seg := range segs {
		if i > 0 {
			b.WriteByte('\n')
		}
		if seg.fence != nil {
			panel, err := renderFence(*seg.fence, m.width, m.bg, m.theme, m.styleCfg)
			if err != nil {
				return "", err
			}
			b.WriteString(panel)
			continue
		}
		prose := strings.TrimSpace(seg.prose)
		if prose == "" {
			continue
		}
		out, err := m.renderer.Render(prose)
		if err != nil {
			return "", err
		}
		b.WriteString(strings.TrimRight(out, "\n"))
	}
	return b.String(), nil
}

// SetWidth rebuilds the underlying Glamour renderer with a new wrap width.
func (m *Markdown) SetWidth(style string, width int) error {
	if style == "" || style == "auto" {
		style = "dark"
	}
	if width <= 0 {
		width = 80
	}
	th := lookupTheme(style)
	r, err := newRenderer(style, width, th.StyleConfig)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.renderer = r
	m.style = style
	m.width = width
	m.bg = th.CodeBG
	m.theme = th.ChromaName
	m.styleCfg = th.StyleConfig
	return nil
}
