package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
)

func TestExtraCommandRegistered(t *testing.T) {
	m := newTestModel(t)
	m.registry = newCommandRegistry([]Command{{
		Names: []string{"/ping"},
		Usage: "/ping",
		Label: "Test ping",
		Run: func(ctx CommandCtx, _ []string) CommandResult {
			ctx.AppendNotice("pong")
			return CommandResult{}
		},
	}})
	m.ready = true
	m.textarea = textarea.New()

	handled, quit := m.handleSlash("/ping")
	if !handled || quit {
		t.Fatalf("handled=%v quit=%v", handled, quit)
	}
	if !strings.Contains(m.transcript, "pong") {
		t.Fatalf("transcript = %q", m.transcript)
	}

	got := slashSuggestions(m.registry, "/pi", nil)
	found := false
	for _, s := range got {
		if s.Completion == "/ping" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing /ping in suggestions: %+v", got)
	}

	m.handleSlash("/help")
	if !strings.Contains(m.transcript, "/ping") {
		t.Fatalf("help missing /ping: %q", m.transcript)
	}
}

func TestUnknownSlashStillHandled(t *testing.T) {
	m := newTestModel(t)
	m.textarea = textarea.New()
	handled, quit := m.handleSlash("/notacommand")
	if !handled || quit {
		t.Fatalf("handled=%v quit=%v", handled, quit)
	}
	if !strings.Contains(m.transcript, "Unknown command") {
		t.Fatalf("transcript = %q", m.transcript)
	}
}
