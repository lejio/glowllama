package render

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/lipgloss"
)

// Code panel rendering: fenced blocks become full-width Chroma panels with a
// solid background. Most of the complexity here exists to close "holes" where
// terminals show the default background through tabs, resets, or unstyled cells.

const (
	codeBGDark  = "#1e1e2e"
	codeBGLight = "#e8e8f0"
)

var chromaMu sync.Mutex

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
	b.WriteString(padLine(header, width, bg))
	b.WriteByte('\n')

	lines := strings.Split(highlighted, "\n")
	for _, line := range lines {
		// Defensive: any tab that survived highlighting still needs expansion.
		line = expandTabsInANSILine(line, 4)
		b.WriteString(padLine(line, width, bg))
		b.WriteByte('\n')
	}
	b.WriteString(padLine("", width, bg))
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

func padLine(line string, width int, bg string) string {
	line = ensureLineBackground(line, bg)
	w := lipgloss.Width(line)
	if w < width {
		line += bgCSI(bg) + strings.Repeat(" ", width-w)
	}
	// Reset so panel background cannot bleed into following prose lines.
	return line + "\x1b[0m"
}

// bgCSI returns a truecolor background SGR for a #RRGGBB (or RRGGBB) color.
func bgCSI(hex string) string {
	r, g, b := parseHexRGB(hex)
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
}

func parseHexRGB(hex string) (r, g, b int) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0x1e, 0x1e, 0x2e
	}
	ri, err1 := strconv.ParseUint(hex[0:2], 16, 8)
	gi, err2 := strconv.ParseUint(hex[2:4], 16, 8)
	bi, err3 := strconv.ParseUint(hex[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0x1e, 0x1e, 0x2e
	}
	return int(ri), int(gi), int(bi)
}

// ensureLineBackground makes sure every visible cell on a line has the panel
// background. Chroma often leaves plain/fallback text unstyled, and \x1b[0m
// clears the background before trailing padding — both show up as holes.
func ensureLineBackground(line, bg string) string {
	if line == "" {
		return line
	}
	set := bgCSI(bg)
	r, g, b := parseHexRGB(bg)
	bgParams := fmt.Sprintf("48;2;%d;%d;%d", r, g, b)

	var out strings.Builder
	bgActive := false
	i := 0
	for i < len(line) {
		if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) {
				c := line[j]
				if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
					break
				}
				j++
			}
			if j >= len(line) {
				out.WriteString(line[i:])
				break
			}
			seq := line[i+2 : j]
			code := line[j]
			if code == 'm' {
				seq, bgActive = augmentSGR(seq, bgParams, bgActive)
				out.WriteString("\x1b[")
				out.WriteString(seq)
				out.WriteByte('m')
			} else {
				out.WriteString(line[i : j+1])
			}
			i = j + 1
			continue
		}

		start := i
		for i < len(line) && line[i] != '\x1b' {
			i++
		}
		run := line[start:i]
		if !bgActive {
			out.WriteString(set)
			bgActive = true
		}
		out.WriteString(run)
	}
	return out.String()
}

// augmentSGR injects the panel background into SGR params when missing, and
// reports whether background is active after this sequence.
func augmentSGR(seq, bgParams string, bgActive bool) (string, bool) {
	if seq == "" || seq == "0" {
		return seq, false
	}
	parts := strings.Split(seq, ";")
	hasBG := false
	resetBG := false
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p == "48" || strings.HasPrefix(p, "48:") {
			hasBG = true
		}
		if p == "49" {
			resetBG = true
		}
	}
	if resetBG {
		return seq, false
	}
	if hasBG {
		return seq, true
	}
	_ = bgActive
	return seq + ";" + bgParams, true
}
