package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
)

func TestTextareaPlaceholderFillsWidth(t *testing.T) {
	const width = 80
	ta := textarea.New()
	ta.Placeholder = "Ask anything… (/help for commands)"
	ta.Prompt = "❯ "
	ta.SetHeight(1)
	ta.MaxWidth = 0
	ta.Focus()
	ta.SetWidth(width)
	applyTextareaStyles(&ta, width)

	view := padInputLine(ta.View(), width)
	if !strings.Contains(view, "Ask anything") {
		t.Fatalf("placeholder text missing: %q", view)
	}
	line := strings.Split(view, "\n")[0]
	if lipgloss.Width(line) != width {
		t.Fatalf("placeholder line width = %d, want %d", lipgloss.Width(line), width)
	}
}

func TestPadInputLine(t *testing.T) {
	got := padInputLine("❯ hello", 20)
	if lipgloss.Width(got) != 20 {
		t.Fatalf("width = %d, want 20 (%q)", lipgloss.Width(got), got)
	}
}
