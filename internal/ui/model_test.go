package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/geneni/glowllama/internal/ollama"
	"github.com/geneni/glowllama/internal/render"
)

func newTestModel(t *testing.T) *Model {
	t.Helper()
	r, err := render.New(render.Options{Style: "dark", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	return &Model{
		cfg:      Config{Model: "test"},
		renderer: r,
		history:  nil,
		session:  newSession(),
	}
}

func TestApplyTokenAppends(t *testing.T) {
	m := newTestModel(t)
	m.ApplyToken("Hello")
	m.ApplyToken(" world")
	if !m.Streaming() {
		t.Fatal("expected streaming")
	}
	if m.StreamRaw() != "Hello world" {
		t.Fatalf("got %q", m.StreamRaw())
	}
}

func TestApplyDoneFinalizesHistory(t *testing.T) {
	m := newTestModel(t)
	m.history = []ollama.Message{{Role: "user", Content: "hi"}}
	m.ApplyToken("# Title\n\nok")
	m.ApplyDone()
	if m.Streaming() {
		t.Fatal("expected not streaming")
	}
	if m.StreamRaw() != "" {
		t.Fatal("expected cleared stream")
	}
	h := m.History()
	if len(h) != 2 || h[1].Role != "assistant" || h[1].Content != "# Title\n\nok" {
		t.Fatalf("history = %+v", h)
	}
	if m.Transcript() == "" {
		t.Fatal("expected transcript")
	}
}

func TestApplyCancelWithPartial(t *testing.T) {
	m := newTestModel(t)
	m.history = []ollama.Message{{Role: "user", Content: "hi"}}
	m.ApplyToken("partial")
	m.ApplyCancel()
	if m.Streaming() {
		t.Fatal("expected not streaming")
	}
	h := m.History()
	if len(h) != 2 || h[1].Content != "partial" {
		t.Fatalf("history = %+v", h)
	}
}

func TestApplyCancelEmpty(t *testing.T) {
	m := newTestModel(t)
	m.streaming = true
	m.ApplyCancel()
	if m.Streaming() {
		t.Fatal("expected not streaming")
	}
	if len(m.History()) != 0 {
		t.Fatal("expected empty history")
	}
}

func TestUpdateStreamMessages(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.streaming = true
	m.events = nil

	updated, _ := m.Update(streamTokenMsg{Content: "Hi"})
	um := updated.(Model)
	if um.streamRaw != "Hi" {
		t.Fatalf("streamRaw = %q", um.streamRaw)
	}

	um.streamRaw = "Hi"
	um.streaming = true
	updated, _ = um.Update(streamDoneMsg{})
	um = updated.(Model)
	if um.streaming {
		t.Fatal("expected done to clear streaming")
	}
	if len(um.history) != 1 || um.history[0].Content != "Hi" {
		t.Fatalf("history = %+v", um.history)
	}
}

func TestUpdateStreamError(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.streaming = true
	m.streamRaw = "x"
	updated, _ := m.Update(streamErrMsg{Err: errTest("boom")})
	um := updated.(Model)
	if um.streaming {
		t.Fatal("expected not streaming")
	}
	if um.showErr != "boom" {
		t.Fatalf("showErr = %q", um.showErr)
	}
}

func TestUpdateStreamDoneToks(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.streaming = true
	m.streamRaw = "Hi"
	updated, _ := m.Update(streamDoneMsg{TokensPerSec: 42.5, EvalCount: 10, EvalDuration: 1e9})
	um := updated.(Model)
	if um.streaming {
		t.Fatal("expected not streaming")
	}
	if um.LastToksPerSec() != 42.5 {
		t.Fatalf("tok/s = %v", um.LastToksPerSec())
	}
	if !strings.Contains(um.Status(), "42.5 tok/s") {
		t.Fatalf("status = %q", um.Status())
	}
}

func TestUpdateTokenCountsApprox(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.streaming = true
	m.streamStart = time.Now().Add(-1 * time.Second)
	updated, _ := m.Update(streamTokenMsg{Content: "abcd"})
	um := updated.(Model)
	if um.ApproxTokens() != 4 {
		t.Fatalf("approx = %d", um.ApproxTokens())
	}
	if !strings.Contains(um.Status(), "tok/s") {
		t.Fatalf("status = %q", um.Status())
	}
}

func TestSlashCopyReply(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.history = []ollama.Message{
		{Role: "assistant", Content: "hello **world**"},
	}
	m.textarea = textarea.New()
	m.textarea.SetValue("/copy")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	st := um.Status()
	if st != "copied last reply" && st != "copy failed" && st != "nothing to copy" {
		t.Fatalf("status = %q", st)
	}
	if um.textarea.Value() != "" {
		t.Fatal("expected textarea cleared")
	}
}

func TestSlashCopyCodeBlockIndexed(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.history = []ollama.Message{
		{Role: "assistant", Content: "see:\n```go\nfirst\n```\n\nand:\n```\nsecond\n```\n"},
	}
	m.textarea = textarea.New()
	m.textarea.SetValue("/y 1")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	st := um.Status()
	if st != "copied code block (1/2)" && st != "copy failed" {
		t.Fatalf("status = %q", st)
	}
}

func TestSlashCopyCodeBlockLast(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.history = []ollama.Message{
		{Role: "assistant", Content: "```\na\n```\n```\nb\n```\n"},
	}
	m.textarea = textarea.New()
	m.textarea.SetValue("/y")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	st := um.Status()
	if st != "copied code block (2/2)" && st != "copy failed" {
		t.Fatalf("status = %q", st)
	}
}

func TestSlashCopyCodeBlockOutOfRange(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.history = []ollama.Message{
		{Role: "assistant", Content: "```\nonly\n```\n"},
	}
	m.textarea = textarea.New()
	m.textarea.SetValue("/y 9")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if um.Status() != "no code block 9 (have 1)" {
		t.Fatalf("status = %q", um.Status())
	}
}

func TestSlashCopyCodeBlockNone(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.history = []ollama.Message{
		{Role: "assistant", Content: "no fences"},
	}
	m.textarea = textarea.New()
	m.textarea.SetValue("/y")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if um.Status() != "no code block to copy" {
		t.Fatalf("status = %q", um.Status())
	}
}

func TestBareCYDoesNotCopy(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.history = []ollama.Message{
		{Role: "assistant", Content: "```\ncode\n```\n"},
	}
	m.textarea = textarea.New()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	um := updated.(Model)
	if strings.Contains(um.Status(), "copied") {
		t.Fatalf("bare y should not copy, status = %q", um.Status())
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
