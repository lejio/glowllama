package render

import (
	"bytes"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/lipgloss"
)

const (
	codeBGDark  = "#1e1e2e"
	codeBGLight = "#e8e8f0"
)

var chromaMu sync.Mutex

func codeBGForStyle(style string) string {
	if style == "light" {
		return codeBGLight
	}
	return codeBGDark
}

func chromaThemeName(style string) string {
	if style == "light" {
		return "glowllama-light"
	}
	return "glowllama-dark"
}

func ensureChromaStyle(theme string, cfg ansi.StyleConfig) {
	chromaMu.Lock()
	defer chromaMu.Unlock()
	if _, ok := styles.Registry[theme]; ok {
		return
	}
	registerChromaFromConfig(theme, cfg)
}

func registerChromaFromConfig(theme string, cfg ansi.StyleConfig) {
	rules := cfg.CodeBlock
	if rules.Chroma == nil {
		return
	}
	c := rules.Chroma
	styles.Register(chroma.MustNewStyle(theme, chroma.StyleEntries{
		chroma.Background:          chromaEntry(c.Background),
		chroma.Whitespace:          chromaEntry(c.Background),
		chroma.Text:                chromaEntry(c.Text),
		chroma.Error:               chromaEntry(c.Error),
		chroma.Comment:             chromaEntry(c.Comment),
		chroma.CommentPreproc:      chromaEntry(c.CommentPreproc),
		chroma.Keyword:             chromaEntry(c.Keyword),
		chroma.KeywordReserved:     chromaEntry(c.KeywordReserved),
		chroma.KeywordNamespace:    chromaEntry(c.KeywordNamespace),
		chroma.KeywordType:         chromaEntry(c.KeywordType),
		chroma.Operator:            chromaEntry(c.Operator),
		chroma.Punctuation:         chromaEntry(c.Punctuation),
		chroma.Name:                chromaEntry(c.Name),
		chroma.NameBuiltin:         chromaEntry(c.NameBuiltin),
		chroma.NameTag:             chromaEntry(c.NameTag),
		chroma.NameAttribute:       chromaEntry(c.NameAttribute),
		chroma.NameClass:           chromaEntry(c.NameClass),
		chroma.NameDecorator:       chromaEntry(c.NameDecorator),
		chroma.NameFunction:        chromaEntry(c.NameFunction),
		chroma.LiteralNumber:       chromaEntry(c.LiteralNumber),
		chroma.LiteralString:       chromaEntry(c.LiteralString),
		chroma.LiteralStringEscape: chromaEntry(c.LiteralStringEscape),
		chroma.GenericDeleted:      chromaEntry(c.GenericDeleted),
		chroma.GenericEmph:         chromaEntry(c.GenericEmph),
		chroma.GenericInserted:     chromaEntry(c.GenericInserted),
		chroma.GenericStrong:       chromaEntry(c.GenericStrong),
		chroma.GenericSubheading:   chromaEntry(c.GenericSubheading),
	}))
}

func chromaEntry(p ansi.StylePrimitive) string {
	var parts []string
	if p.Color != nil {
		parts = append(parts, *p.Color)
	}
	if p.BackgroundColor != nil {
		parts = append(parts, "bg:"+*p.BackgroundColor)
	}
	if p.Italic != nil && *p.Italic {
		parts = append(parts, "italic")
	}
	if p.Bold != nil && *p.Bold {
		parts = append(parts, "bold")
	}
	if p.Underline != nil && *p.Underline {
		parts = append(parts, "underline")
	}
	return strings.Join(parts, " ")
}

// renderFence highlights a fence and pads every line to width with panel background.
func renderFence(f Fence, width int, bg, theme string, styleCfg ansi.StyleConfig) (string, error) {
	ensureChromaStyle(theme, styleCfg)
	if width <= 0 {
		width = 80
	}
	padStyle := lipgloss.NewStyle().Background(lipgloss.Color(bg))

	// Expand tabs to spaces before highlighting. Literal tabs are drawn by the
	// terminal as transparent gaps, so they punch holes in the panel background.
	code := expandTabs(f.Code, 4)
	highlighted, err := highlightCode(code, f.Lang, theme)
	if err != nil {
		highlighted = code
	}

	var b strings.Builder
	header := ""
	if f.Lang != "" {
		header = " " + f.Lang + " "
	}
	b.WriteString(padLine(header, width, padStyle))
	b.WriteByte('\n')

	lines := strings.Split(highlighted, "\n")
	for _, line := range lines {
		// Defensive: any tab that survived highlighting still needs expansion.
		line = expandTabsInANSILine(line, 4)
		b.WriteString(padLine(line, width, padStyle))
		b.WriteByte('\n')
	}
	b.WriteString(padLine("", width, padStyle))
	return strings.TrimRight(b.String(), "\n"), nil
}

// expandTabs replaces tabs with spaces using tab stops of tabWidth columns.
func expandTabs(s string, tabWidth int) string {
	if tabWidth <= 0 {
		tabWidth = 4
	}
	if !strings.ContainsRune(s, '\t') {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteRune(r)
			col = 0
		case '\t':
			spaces := tabWidth - (col % tabWidth)
			b.WriteString(strings.Repeat(" ", spaces))
			col += spaces
		default:
			b.WriteRune(r)
			col++
		}
	}
	return b.String()
}

// expandTabsInANSILine expands tabs in a string that may contain ANSI escapes,
// counting only visible runes toward tab stops.
func expandTabsInANSILine(s string, tabWidth int) string {
	if !strings.ContainsRune(s, '\t') {
		return s
	}
	if tabWidth <= 0 {
		tabWidth = 4
	}
	var b strings.Builder
	col := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			b.WriteRune(r)
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			inEsc = true
			b.WriteRune(r)
			continue
		}
		if r == '\t' {
			spaces := tabWidth - (col % tabWidth)
			b.WriteString(strings.Repeat(" ", spaces))
			col += spaces
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

func highlightCode(code, lang, theme string) (string, error) {
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Analyse(code)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	style := styles.Get(theme)
	if style == nil {
		style = styles.Fallback
	}
	formatter := formatters.Get("terminal16m")
	if formatter == nil {
		formatter = formatters.Fallback
	}
	iterator, err := lexer.Tokenise(nil, code)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, iterator); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

func padLine(line string, width int, padStyle lipgloss.Style) string {
	// Plain lines (headers): paint the whole row with the panel background.
	if !strings.ContainsRune(line, '\x1b') {
		content := line
		if lipgloss.Width(content) < width {
			content += strings.Repeat(" ", width-lipgloss.Width(content))
		}
		return padStyle.MaxWidth(width).Width(width).Render(content)
	}

	// Chroma leaves leading/indent whitespace unstyled, which shows as holes.
	line = paintBareSpaces(line, padStyle)
	w := lipgloss.Width(line)
	if w >= width {
		return line
	}
	return line + padStyle.Render(strings.Repeat(" ", width-w))
}

// paintBareSpaces wraps runs of spaces/tabs that sit outside ANSI escapes
// with the panel background style so indentation is not transparent.
func paintBareSpaces(line string, padStyle lipgloss.Style) string {
	var b strings.Builder
	var spaces strings.Builder
	flush := func() {
		if spaces.Len() == 0 {
			return
		}
		b.WriteString(padStyle.Render(spaces.String()))
		spaces.Reset()
	}

	inEsc := false
	for _, r := range line {
		if inEsc {
			b.WriteRune(r)
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			flush()
			inEsc = true
			b.WriteRune(r)
			continue
		}
		if r == ' ' || r == '\t' {
			if r == '\t' {
				spaces.WriteByte(' ')
			} else {
				spaces.WriteByte(' ')
			}
			continue
		}
		flush()
		b.WriteRune(r)
	}
	flush()
	return b.String()
}
