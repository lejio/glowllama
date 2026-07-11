package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"

	"github.com/geneni/glowllama/render"
)

// uiStyles holds lipgloss styles derived from render.Theme.Chrome.
type uiStyles struct {
	title         lipgloss.Style
	user          lipgloss.Style
	assistant     lipgloss.Style
	err           lipgloss.Style
	help          lipgloss.Style
	status        lipgloss.Style
	rule          lipgloss.Style
	suggest       lipgloss.Style
	suggestActive lipgloss.Style
	spinner       lipgloss.Style
	meter         lipgloss.Style
	meterWarn     lipgloss.Style
	inputBG       lipgloss.Color
	chrome        render.Chrome
}

func buildStylesFrom(c render.Chrome) uiStyles {
	fg := func(s string) lipgloss.Color {
		if s == "" {
			return lipgloss.Color("244")
		}
		return lipgloss.Color(s)
	}
	return uiStyles{
		title:         lipgloss.NewStyle().Bold(true).Foreground(fg(c.Title)),
		user:          lipgloss.NewStyle().Bold(true).Foreground(fg(c.User)),
		assistant:     lipgloss.NewStyle().Bold(true).Foreground(fg(c.Assistant)),
		err:           lipgloss.NewStyle().Foreground(fg(c.Error)),
		help:          lipgloss.NewStyle().Foreground(fg(c.Help)),
		status:        lipgloss.NewStyle().Foreground(fg(c.Status)),
		rule:          lipgloss.NewStyle().Foreground(fg(c.Rule)),
		suggest:       lipgloss.NewStyle().Foreground(fg(c.Suggest)),
		suggestActive: lipgloss.NewStyle().Foreground(fg(c.SuggestActive)).Bold(true),
		spinner:       lipgloss.NewStyle().Foreground(fg(c.Spinner)),
		meter:         lipgloss.NewStyle().Foreground(fg(c.Meter)),
		meterWarn:     lipgloss.NewStyle().Foreground(fg(c.MeterWarn)),
		inputBG:       fg(c.InputBG),
		chrome:        c,
	}
}

func stylesForTheme(styleName string) uiStyles {
	return buildStylesFrom(render.LookupTheme(styleName).Chrome)
}

// applyTextareaStyles paints the input row from chrome colors so focused and
// blurred states share the same InputBG (full-width bar look).
func applyTextareaStyles(ta *textarea.Model, s uiStyles, width int) {
	_ = width
	bg := s.inputBG
	base := lipgloss.NewStyle().Background(bg)
	prompt := lipgloss.NewStyle().Foreground(lipgloss.Color(s.chrome.InputPrompt)).Background(bg)
	placeholder := lipgloss.NewStyle().Foreground(lipgloss.Color(s.chrome.InputPlaceholder)).Background(bg)
	text := lipgloss.NewStyle().Background(bg)
	if s.chrome.InputText != "" {
		text = text.Foreground(lipgloss.Color(s.chrome.InputText))
	}
	cursorLine := lipgloss.NewStyle().Background(bg)

	ta.FocusedStyle.Base = base
	ta.FocusedStyle.Prompt = prompt
	ta.FocusedStyle.Placeholder = placeholder
	ta.FocusedStyle.Text = text
	ta.FocusedStyle.CursorLine = cursorLine

	blurPrompt := s.chrome.InputBlurPrompt
	if blurPrompt == "" {
		blurPrompt = "244"
	}
	blurText := s.chrome.InputBlurText
	if blurText == "" {
		blurText = "245"
	}

	ta.BlurredStyle.Base = base
	ta.BlurredStyle.Prompt = prompt.Foreground(lipgloss.Color(blurPrompt))
	ta.BlurredStyle.Placeholder = placeholder
	ta.BlurredStyle.Text = text.Foreground(lipgloss.Color(blurText))
	ta.BlurredStyle.CursorLine = cursorLine
}

// padInputLine extends each input row to the full terminal width with background.
func padInputLine(view string, width int, bg lipgloss.Color) string {
	if width <= 0 {
		return view
	}
	bgStyle := lipgloss.NewStyle().Background(bg)
	trimNL := strings.HasSuffix(view, "\n")
	body := strings.TrimRight(view, "\n")
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		// Bubbles' placeholder view often pads with plain spaces after \x1b[0m,
		// which inflate lipgloss.Width but paint no background. Strip those so
		// we can re-pad with a styled background.
		line = stripTrailingUnstyled(line)
		w := lipgloss.Width(line)
		if w < width {
			line += bgStyle.Render(strings.Repeat(" ", width-w))
		}
		lines[i] = line
	}
	out := strings.Join(lines, "\n")
	if trimNL {
		out += "\n"
	}
	return out
}
