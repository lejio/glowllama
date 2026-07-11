package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestTextareaPlaceholderFillsWidth(t *testing.T) {
	ensureUITestThemes(t)
	lipgloss.SetColorProfile(termenv.TrueColor)
	const width = 80
	ta := textarea.New()
	ta.Placeholder = "Ask anything… (/help for commands)"
	ta.Prompt = "❯ "
	ta.SetHeight(1)
	ta.ShowLineNumbers = false
	ta.MaxWidth = 0
	ta.Focus()
	styles := stylesForTheme("dark")
	applyTextareaStyles(&ta, styles, width)
	ta.SetWidth(width)

	raw := ta.View()
	rawLine := strings.Split(strings.TrimRight(raw, "\n"), "\n")[0]
	if lipgloss.Width(stripTrailingUnstyled(rawLine)) >= width {
		t.Fatalf("expected raw placeholder to have unstyled trailing pad, got %q", rawLine)
	}

	view := padInputLine(raw, width, styles.inputBG)
	// First grapheme is the cursor; remainder is "sk anything…"
	if !strings.Contains(view, "sk anything") {
		t.Fatalf("placeholder text missing: %q", view)
	}
	line := strings.Split(strings.TrimRight(view, "\n"), "\n")[0]
	if lipgloss.Width(line) != width {
		t.Fatalf("placeholder line width = %d, want %d", lipgloss.Width(line), width)
	}
	// Trailing padding must carry background after the placeholder text.
	idx := strings.LastIndex(line, "48;")
	if idx < 0 {
		t.Fatalf("missing background CSI: %q", line)
	}
	if !strings.Contains(line[idx:], " ") {
		t.Fatalf("background CSI not applied to trailing pad: %q", line[idx:])
	}
}

func TestPadInputLine(t *testing.T) {
	ensureUITestThemes(t)
	lipgloss.SetColorProfile(termenv.TrueColor)
	bg := stylesForTheme("dark").inputBG
	got := padInputLine("❯ hello", 20, bg)
	if lipgloss.Width(got) != 20 {
		t.Fatalf("width = %d, want 20 (%q)", lipgloss.Width(got), got)
	}
}

func TestPadInputLineRepaintsPlainTrailingSpaces(t *testing.T) {
	ensureUITestThemes(t)
	lipgloss.SetColorProfile(termenv.TrueColor)
	bg := stylesForTheme("dark").inputBG
	raw := "\x1b[48;5;236m❯ Ask anything\x1b[0m" + strings.Repeat(" ", 40) + "\x1b[0m"
	got := padInputLine(raw, 80, bg)
	if lipgloss.Width(got) != 80 {
		t.Fatalf("width = %d, want 80", lipgloss.Width(got))
	}
	idx := strings.LastIndex(got, "48;")
	if idx < 0 || !strings.Contains(got[idx:], " ") {
		t.Fatalf("expected styled trailing pad, got %q", got)
	}
}
