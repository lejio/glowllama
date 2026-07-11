package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/geneni/glowllama/internal/ollama"
)

func TestSlashClear(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.session.System = "be helpful"
	m.history = []ollama.Message{
		{Role: "system", Content: "be helpful"},
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "hello"},
	}
	m.transcript = "old transcript"
	m.textarea = textarea.New()
	m.textarea.SetValue("/clear")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if len(um.history) != 1 || um.history[0].Role != "system" {
		t.Fatalf("history = %+v", um.history)
	}
	if !strings.Contains(um.transcript, "Cleared session context") {
		t.Fatalf("transcript = %q", um.transcript)
	}
	if strings.Contains(um.transcript, "old transcript") {
		t.Fatal("expected old transcript cleared")
	}
}

func TestSlashUnknownNotSentToModel(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.textarea.SetValue("/foo")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if um.streaming {
		t.Fatal("unknown slash must not start chat")
	}
	if len(um.history) != 0 {
		t.Fatalf("history = %+v", um.history)
	}
	if !strings.Contains(um.transcript, "Unknown command '/foo'") {
		t.Fatalf("transcript = %q", um.transcript)
	}
}

func TestSlashSetParameter(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	handled, quit := m.handleSlash("/set parameter temperature 0.2")
	if !handled || quit {
		t.Fatalf("handled=%v quit=%v", handled, quit)
	}
	if m.session.Options["temperature"] != 0.2 {
		t.Fatalf("options = %#v", m.session.Options)
	}
	if !strings.Contains(m.transcript, "temperature") {
		t.Fatalf("transcript = %q", m.transcript)
	}
}

func TestSlashSetSystemAndNohistory(t *testing.T) {
	m := newTestModel(t)
	m.textarea = textarea.New()
	m.handleSlash("/set system You are terse")
	if m.session.System != "You are terse" {
		t.Fatalf("system = %q", m.session.System)
	}
	if len(m.history) != 1 || m.history[0].Role != "system" {
		t.Fatalf("history = %+v", m.history)
	}
	m.handleSlash("/set nohistory")
	if m.session.KeepHistory {
		t.Fatal("expected nohistory")
	}
	m.history = append(m.history,
		ollama.Message{Role: "user", Content: "old"},
		ollama.Message{Role: "assistant", Content: "a"},
		ollama.Message{Role: "user", Content: "new"},
	)
	msgs := m.messagesForChat()
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1].Content != "new" {
		t.Fatalf("messagesForChat = %+v", msgs)
	}
}

func TestSlashHelpAndQuit(t *testing.T) {
	m := newTestModel(t)
	m.textarea = textarea.New()
	handled, quit := m.handleSlash("/?")
	if !handled || quit {
		t.Fatal("help")
	}
	if !strings.Contains(m.transcript, "/clear") {
		t.Fatalf("help missing: %q", m.transcript)
	}
	handled, quit = m.handleSlash("/? shortcuts")
	if !handled || quit || !strings.Contains(m.transcript, "Ctrl+J") {
		t.Fatalf("shortcuts: %q", m.transcript)
	}
	handled, quit = m.handleSlash("/bye")
	if !handled || !quit {
		t.Fatalf("bye handled=%v quit=%v", handled, quit)
	}
}

func TestSlashYParse(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.history = []ollama.Message{{Role: "assistant", Content: "```\nx\n```\n"}}
	handled, _ := m.handleSlash("/y 1")
	if !handled {
		t.Fatal("expected handled")
	}
	nt := m.Notice()
	if nt != "copied code block (1/1)" && nt != "copy failed" {
		t.Fatalf("notice = %q", nt)
	}
}

func TestSlashLoad(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/show":
			_, _ = w.Write([]byte(`{"details":{"family":"test"}}`))
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"new-model"}]}`))
		case "/api/ps":
			_, _ = w.Write([]byte(`{"models":[]}`))
		default:
			t.Errorf("path = %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.client = ollama.NewClient(srv.URL)
	m.cfg.Model = "old"
	m.history = []ollama.Message{{Role: "user", Content: "hi"}}
	m.transcript = "chat"
	m.handleSlash("/load new-model")
	if m.cfg.Model != "new-model" {
		t.Fatalf("model = %q", m.cfg.Model)
	}
	if len(m.history) != 0 {
		t.Fatalf("history = %+v", m.history)
	}
	if !strings.Contains(m.transcript, "Loaded new-model") {
		t.Fatalf("transcript = %q", m.transcript)
	}
	if !strings.Contains(m.status, "new-model") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestSlashShowInfo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"details":{"family":"qwen","parameter_size":"7B"}}`))
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.client = ollama.NewClient(srv.URL)
	m.handleSlash("/show info")
	if !strings.Contains(m.transcript, "Family") {
		t.Fatalf("transcript = %q", m.transcript)
	}
}

func TestSlashShowKeepsModelStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"system":""}`))
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.client = ollama.NewClient(srv.URL)
	m.cfg.Model = "qwen3-coder:30b"
	m.status = m.readyStatus()

	m.handleSlash("/show system")
	if m.Notice() != "show system" {
		t.Fatalf("notice = %q", m.Notice())
	}
	if !strings.Contains(m.Status(), "model qwen3-coder:30b") {
		t.Fatalf("status should keep model line, got %q", m.Status())
	}
	if strings.Contains(m.Status(), "show system") {
		t.Fatalf("status should not be overwritten: %q", m.Status())
	}
}

func TestNoticeClearedOnNextCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"system":"hi"}`))
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.client = ollama.NewClient(srv.URL)
	m.status = m.readyStatus()

	m.handleSlash("/show system")
	if m.Notice() != "show system" {
		t.Fatalf("notice = %q", m.Notice())
	}
	m.handleSlash("/set history")
	if m.Notice() != "history on" {
		t.Fatalf("notice replaced = %q", m.Notice())
	}
}

func TestNoticeClearedOnStartPrompt(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.client = ollama.NewClient("http://127.0.0.1:1")
	m.setNotice("show system")
	updated, _ := m.startPrompt("hello")
	um := updated.(Model)
	if um.Notice() != "" {
		t.Fatalf("notice should clear on chat, got %q", um.Notice())
	}
}
