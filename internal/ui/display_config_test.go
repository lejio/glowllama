package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
)

func TestDisplayConfigHidesTokensAndRules(t *testing.T) {
	m := newTestModel(t)
	m.width = 40
	m.cfg.Display = &DisplayConfig{
		ShowTokens:  false,
		ShowContext: true,
		ShowWelcome: true,
		ShowRules:   false,
		UserLabel:   "You",
		AssistantLabel: "Assistant",
	}
	h := m.roleHeader("You", m.styles.user, 12, true)
	if strings.Contains(h, "tok") {
		t.Fatalf("tokens should be hidden: %q", h)
	}
	if strings.Contains(h, "─") {
		t.Fatalf("rules should be hidden: %q", h)
	}
}

func TestDisplayConfigCustomLabels(t *testing.T) {
	m := newTestModel(t)
	m.cfg.Display = &DisplayConfig{
		ShowTokens: true, ShowContext: true, ShowWelcome: true, ShowRules: true,
		UserLabel: "Human", AssistantLabel: "Agent",
	}
	if m.userLabel() != "Human" || m.assistantLabel() != "Agent" {
		t.Fatalf("labels = %q / %q", m.userLabel(), m.assistantLabel())
	}
	m.width = 40
	block := m.roleHeader(m.userLabel(), m.styles.user, 1, true) + "hi\n\n"
	if !strings.Contains(block, "Human") {
		t.Fatalf("missing Human: %q", block)
	}
	if strings.Contains(block, "You") {
		t.Fatalf("still has You: %q", block)
	}
}

func TestDisplayConfigHidesContextMeter(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.ctxMax = 8192
	m.ctxUsed = 1200
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.cfg.Display = &DisplayConfig{
		ShowTokens: true, ShowContext: false, ShowWelcome: true, ShowRules: true,
	}
	view := m.View()
	if strings.Contains(view, "1.2k") || strings.Contains(view, "8.2k") {
		t.Fatalf("context meter should be hidden: %q", view)
	}
}

func TestDisplayConfigHidesWelcome(t *testing.T) {
	m := newTestModel(t)
	m.cfg.Model = "test-model"
	m.cfg.Display = &DisplayConfig{
		ShowTokens: true, ShowContext: true, ShowWelcome: false, ShowRules: true,
	}
	if m.welcome() != "" {
		t.Fatalf("welcome = %q", m.welcome())
	}
}

func TestSessionSeedApplied(t *testing.T) {
	ensureUITestThemes(t)
	on := true
	m, err := New(Config{
		Model: "seed-model",
		Style: "dark",
		Width: 60,
		SessionSeed: &SessionSeed{
			System:      "be helpful",
			Verbose:     false,
			WordWrap:    true,
			KeepHistory: false,
			Format:      "json",
			Think:       &on,
			Options:     map[string]any{"num_ctx": 4096},
		},
		Display: &DisplayConfig{
			ShowTokens: true, ShowContext: true, ShowWelcome: true, ShowRules: true,
			UserLabel: "You", AssistantLabel: "Assistant",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.session.System != "be helpful" || m.session.Verbose || m.session.KeepHistory {
		t.Fatalf("session = %+v", m.session)
	}
	if m.session.Format != "json" || m.session.Think == nil || !*m.session.Think {
		t.Fatalf("format/think = %+v", m.session)
	}
	if len(m.history) != 1 || m.history[0].Role != "system" || m.history[0].Content != "be helpful" {
		t.Fatalf("history = %+v", m.history)
	}
	if m.CtxMax() != 4096 {
		t.Fatalf("ctxMax = %d", m.CtxMax())
	}
}

func TestInputPlaceholderFromDisplay(t *testing.T) {
	ensureUITestThemes(t)
	m, err := New(Config{
		Model: "m",
		Style: "dark",
		Width: 60,
		Display: &DisplayConfig{
			ShowTokens: true, ShowContext: true, ShowWelcome: true, ShowRules: true,
			InputPlaceholder: "custom placeholder",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.textarea.Placeholder != "custom placeholder" {
		t.Fatalf("placeholder = %q", m.textarea.Placeholder)
	}
}

func TestNilDisplayDefaultsShowTokens(t *testing.T) {
	m := newTestModel(t)
	m.width = 40
	h := m.roleHeader("You", m.styles.user, 12, true)
	if !strings.Contains(h, "~12 tok") {
		t.Fatalf("nil Display should show tokens: %q", h)
	}
}

func TestAssistantLabelOnStreamDone(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 40
	m.cfg.Display = &DisplayConfig{
		ShowTokens: true, ShowContext: true, ShowWelcome: true, ShowRules: true,
		UserLabel: "You", AssistantLabel: "Bot",
	}
	m.streaming = true
	m.streamRaw = "Hello"
	updated, _ := m.Update(streamDoneMsg{EvalCount: 3})
	um := updated.(Model)
	if !strings.Contains(um.Transcript(), "Bot") {
		t.Fatalf("transcript = %q", um.Transcript())
	}
}
