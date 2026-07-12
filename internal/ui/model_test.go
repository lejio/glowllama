package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/geneni/glowllama/ollama"
	"github.com/geneni/glowllama/render"
)

func newTestModel(t *testing.T) *Model {
	t.Helper()
	ensureUITestThemes(t)
	r, err := render.New(render.Options{Style: "dark", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	ta := textarea.New()
	ta.SetHeight(1)
	return &Model{
		cfg:      Config{Model: "test"},
		renderer: r,
		registry: newCommandRegistry(nil),
		styles:   stylesForTheme("dark"),
		history:  nil,
		session:  newSession(),
		textarea: ta,
		histIdx:  -1,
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
	m.streamPhase = phaseThinking
	m.events = nil

	updated, _ := m.Update(streamTokenMsg{Content: "Hi"})
	um := updated.(Model)
	if um.streamRaw != "Hi" {
		t.Fatalf("streamRaw = %q", um.streamRaw)
	}
	if um.streamPhase != phaseGenerating {
		t.Fatalf("phase = %d", um.streamPhase)
	}

	um.streamRaw = "Hi"
	um.streaming = true
	updated, _ = um.Update(streamDoneMsg{})
	um = updated.(Model)
	if um.streaming {
		t.Fatal("expected done to clear streaming")
	}
	if um.streamPhase != phaseIdle {
		t.Fatalf("phase = %d", um.streamPhase)
	}
	if len(um.history) != 1 || um.history[0].Content != "Hi" {
		t.Fatalf("history = %+v", um.history)
	}
}

func TestStreamStatusPhases(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.modelLoaded = false
	m.streaming = true
	m.streamPhase = phaseLoading
	m.status = m.streamingStatus()
	if !strings.Contains(m.status, "loading model") {
		t.Fatalf("cold status = %q", m.status)
	}

	updated, _ := m.Update(streamTokenMsg{Thinking: "hmm"})
	um := updated.(Model)
	if um.streamPhase != phaseThinking {
		t.Fatalf("phase after thinking = %d", um.streamPhase)
	}
	if um.streamRaw != "" {
		t.Fatalf("thinking must not append to streamRaw, got %q", um.streamRaw)
	}
	if !strings.Contains(um.Status(), "thinking") {
		t.Fatalf("status = %q", um.Status())
	}

	// Empty content must not flip to generating.
	updated, _ = um.Update(streamTokenMsg{Content: ""})
	um = updated.(Model)
	if um.streamPhase != phaseThinking {
		t.Fatalf("empty content flipped phase to %d", um.streamPhase)
	}

	updated, _ = um.Update(streamTokenMsg{Content: "answer"})
	um = updated.(Model)
	if um.streamPhase != phaseGenerating {
		t.Fatalf("phase after content = %d", um.streamPhase)
	}
	if um.streamRaw != "answer" {
		t.Fatalf("streamRaw = %q", um.streamRaw)
	}
	if !strings.Contains(um.Status(), "generating") && !strings.Contains(um.Status(), "tok/s") {
		t.Fatalf("status = %q", um.Status())
	}
}

func TestStartPromptColdLoadsStatus(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.modelLoaded = false
	m.textarea = textarea.New()
	// Avoid nil client panic in goroutine: use a client that will error quickly.
	m.client = ollama.NewClient("http://127.0.0.1:1")
	updated, _ := m.startPrompt("hi")
	um := updated.(Model)
	if um.streamPhase != phaseLoading {
		t.Fatalf("phase = %d", um.streamPhase)
	}
	if !strings.Contains(um.Status(), "loading model") {
		t.Fatalf("status = %q", um.Status())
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
	m.streamPhase = phaseGenerating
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
	nt := um.Notice()
	if nt != "copied last reply" && nt != "copy failed" && nt != "nothing to copy" {
		t.Fatalf("notice = %q", nt)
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
	nt := um.Notice()
	if nt != "copied code block (1/2)" && nt != "copy failed" {
		t.Fatalf("notice = %q", nt)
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
	nt := um.Notice()
	if nt != "copied code block (2/2)" && nt != "copy failed" {
		t.Fatalf("notice = %q", nt)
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
	if um.Notice() != "no code block 9 (have 1)" {
		t.Fatalf("notice = %q", um.Notice())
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
	if um.Notice() != "no code block to copy" {
		t.Fatalf("notice = %q", um.Notice())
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
	if strings.Contains(um.Notice(), "copied") || strings.Contains(um.Status(), "copied") {
		t.Fatalf("bare y should not copy, notice = %q status = %q", um.Notice(), um.Status())
	}
}

func TestRoleHeaderIncludesRule(t *testing.T) {
	m := newTestModel(t)
	m.width = 40
	h := m.roleHeader("You", m.styles.user, 12, true)
	if !strings.Contains(h, "You") {
		t.Fatalf("missing label: %q", h)
	}
	if !strings.Contains(h, "─") {
		t.Fatalf("missing rule: %q", h)
	}
	if !strings.Contains(h, "~12 tok") {
		t.Fatalf("missing token count: %q", h)
	}
	if lipgloss.Width(m.horizontalRule()) != 40 {
		t.Fatalf("rule width = %d, want 40", lipgloss.Width(m.horizontalRule()))
	}
	m.width = 120
	if lipgloss.Width(m.horizontalRule()) != 120 {
		t.Fatalf("wide rule width = %d, want 120", lipgloss.Width(m.horizontalRule()))
	}
}

func TestEstimateTokens(t *testing.T) {
	if estimateTokens("") != 0 {
		t.Fatal("empty")
	}
	if estimateTokens("abcd") != 1 {
		t.Fatalf("got %d", estimateTokens("abcd"))
	}
	if estimateTokens("abcdefgh") != 2 {
		t.Fatalf("got %d", estimateTokens("abcdefgh"))
	}
}

func TestAssistantHeaderUsesEvalCount(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 40
	m.streaming = true
	m.streamRaw = "Hello world"
	updated, _ := m.Update(streamDoneMsg{EvalCount: 42, PromptEvalCount: 10})
	um := updated.(Model)
	if !strings.Contains(um.Transcript(), "42 tok") {
		t.Fatalf("transcript = %q", um.Transcript())
	}
	if strings.Contains(um.Transcript(), "~42") {
		t.Fatal("exact eval_count should not be marked approximate")
	}
}

func TestRecallInputHistory(t *testing.T) {
	m := newTestModel(t)
	m.pushInputHistory("first")
	m.pushInputHistory("second")
	m.textarea.SetValue("draft")
	m.recallInput(-1)
	if m.textarea.Value() != "second" {
		t.Fatalf("got %q", m.textarea.Value())
	}
	m.recallInput(-1)
	if m.textarea.Value() != "first" {
		t.Fatalf("got %q", m.textarea.Value())
	}
	m.recallInput(1)
	if m.textarea.Value() != "second" {
		t.Fatalf("got %q", m.textarea.Value())
	}
	m.recallInput(1)
	if m.textarea.Value() != "draft" {
		t.Fatalf("restored draft = %q", m.textarea.Value())
	}
}

func TestRecallInputViaKeys(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.pushInputHistory("hello")
	m.textarea.SetValue("")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	um := updated.(Model)
	if um.textarea.Value() != "hello" {
		t.Fatalf("left = %q", um.textarea.Value())
	}
	updated, _ = um.Update(tea.KeyMsg{Type: tea.KeyRight})
	um = updated.(Model)
	if um.textarea.Value() != "" {
		t.Fatalf("right = %q", um.textarea.Value())
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

