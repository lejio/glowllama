package render

import (
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
)

const defaultThrottle = 30 * time.Millisecond

// Markdown renders markdown to ANSI using Glamour for prose and full-width
// Chroma panels for fenced code blocks.
type Markdown struct {
	renderer  *glamour.TermRenderer
	style     string
	width     int
	bg        string
	theme     string
	styleCfg  ansi.StyleConfig
	mu        sync.Mutex
	last      time.Time
	throttle  time.Duration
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

	styleCfg := styleConfigFor(style)
	r, err := newRenderer(style, width, styleCfg)
	if err != nil {
		return nil, err
	}
	return &Markdown{
		renderer: r,
		style:    style,
		width:    width,
		bg:       codeBGForStyle(style),
		theme:    chromaThemeName(style),
		styleCfg: styleCfg,
		throttle: throttle,
	}, nil
}

func styleConfigFor(style string) ansi.StyleConfig {
	switch style {
	case "light":
		return enhancedLightStyle()
	default:
		// dark and unknown named styles: use enhanced dark chroma for fences;
		// Glamour stock path still used for prose when style is not dark/light.
		if style == "dark" || style == "" {
			return enhancedDarkStyle()
		}
		return enhancedDarkStyle()
	}
}

func newRenderer(style string, width int, styleCfg ansi.StyleConfig) (*glamour.TermRenderer, error) {
	opts := []glamour.TermRendererOption{
		glamour.WithWordWrap(width),
		glamour.WithChromaFormatter("terminal16m"),
	}
	switch style {
	case "dark", "":
		opts = append(opts, glamour.WithStyles(styleCfg))
	case "light":
		opts = append(opts, glamour.WithStyles(styleCfg))
	default:
		opts = append(opts, glamour.WithStylePath(style))
	}
	return glamour.NewTermRenderer(opts...)
}

func stringPtr(s string) *string { return &s }

func applyCodeBackground(s *ansi.StyleConfig, bg string) {
	bgPtr := stringPtr(bg)
	s.CodeBlock.StyleBlock.StylePrimitive.BackgroundColor = bgPtr
	s.Code.StylePrimitive.BackgroundColor = bgPtr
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

// Stabilize closes an open fenced code block so partial streams render cleanly.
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
	styleCfg := styleConfigFor(style)
	r, err := newRenderer(style, width, styleCfg)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.renderer = r
	m.style = style
	m.width = width
	m.bg = codeBGForStyle(style)
	m.theme = chromaThemeName(style)
	m.styleCfg = styleCfg
	return nil
}
