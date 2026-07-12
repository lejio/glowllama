package ui

import (
	"testing"

	"github.com/charmbracelet/glamour/styles"

	"github.com/geneni/glowllama/render"
)

func TestUIAppliesThemeChrome(t *testing.T) {
	ensureUITestThemes(t)
	cfg := styles.DarkStyleConfig
	render.RegisterTheme(render.Theme{
		Name:        "ui-chrome-test",
		StyleConfig: cfg,
		CodeBG:      "#111111",
		ChromaName:  "glowllama-ui-chrome-test",
		Chrome: render.Chrome{
			Title:       "93",
			Suggest:     "94",
			InputBG:     "235",
			InputPrompt: "93",
		},
	})

	m, err := New(Config{Model: "test", Style: "ui-chrome-test", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	if m.styles.chrome.Title != "93" {
		t.Fatalf("Title chrome = %q", m.styles.chrome.Title)
	}
	if m.styles.chrome.Suggest != "94" {
		t.Fatalf("Suggest chrome = %q", m.styles.chrome.Suggest)
	}
	if m.styles.chrome.InputBG != "235" {
		t.Fatalf("InputBG chrome = %q", m.styles.chrome.InputBG)
	}
	if m.styles.chrome.Error == "" {
		t.Fatal("expected Error merged from dark theme")
	}
}
