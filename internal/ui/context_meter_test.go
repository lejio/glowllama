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

func TestRingGlyph(t *testing.T) {
	if ringGlyph(0) != "○" {
		t.Fatalf("0 = %q", ringGlyph(0))
	}
	if ringGlyph(1) != "●" {
		t.Fatalf("1 = %q", ringGlyph(1))
	}
	mid := ringGlyph(0.5)
	if mid == "○" || mid == "●" {
		t.Fatalf("mid should be partial, got %q", mid)
	}
}

func TestFormatTokens(t *testing.T) {
	cases := map[int]string{
		0:       "0",
		42:      "42",
		1500:    "1.5k",
		12000:   "12k",
		2_500_000: "2.5M",
	}
	for n, want := range cases {
		if got := formatTokens(n); got != want {
			t.Errorf("formatTokens(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestResolveNumCtxPriority(t *testing.T) {
	info := &ollama.ShowResponse{
		Parameters: "temperature 0.7\nnum_ctx 4096\n",
		ModelInfo:  map[string]any{"qwen3.context_length": float64(262144)},
	}
	if got := resolveNumCtx(map[string]any{"num_ctx": int64(8192)}, info); got != 8192 {
		t.Fatalf("session option = %d", got)
	}
	if got := resolveNumCtx(nil, info); got != 4096 {
		t.Fatalf("parameters = %d", got)
	}
	info.Parameters = ""
	if got := resolveNumCtx(nil, info); got != 262144 {
		t.Fatalf("model_info = %d", got)
	}
}

func TestNumCtxFromParameters(t *testing.T) {
	if n := numCtxFromParameters("num_ctx 2048"); n != 2048 {
		t.Fatalf("got %d", n)
	}
	if n := numCtxFromParameters("temperature 0.8\nnum_ctx 16384\nstop <|end|>"); n != 16384 {
		t.Fatalf("got %d", n)
	}
}

func TestMultilineSameLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"},"done":true,"prompt_eval_count":10,"eval_count":1}` + "\n"))
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.client = ollama.NewClient(srv.URL)
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue(`"""hello world"""`)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if um.multiline {
		t.Fatal("should not stay multiline")
	}
	if !um.streaming {
		t.Fatal("expected chat to start")
	}
	if len(um.history) == 0 || um.history[0].Content != "hello world" {
		t.Fatalf("history = %+v", um.history)
	}
}

func TestMultilineOpenAndClose(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"},"done":true}` + "\n"))
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.height = 40
	m.width = 80
	m.client = ollama.NewClient(srv.URL)
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue(`"""`)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if !um.multiline {
		t.Fatal("expected multiline mode")
	}
	if um.streaming {
		t.Fatal("must not send yet")
	}
	um.textarea.SetValue("line1\nline2\"\"\"")
	updated, _ = um.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um = updated.(Model)
	if um.multiline {
		t.Fatal("expected multiline closed")
	}
	if !um.streaming {
		t.Fatal("expected submit")
	}
	if um.history[0].Content != "line1\nline2" {
		t.Fatalf("content = %q", um.history[0].Content)
	}
}

func TestFooterHint(t *testing.T) {
	if FooterHint() != "/help to see all the commands" {
		t.Fatalf("%q", FooterHint())
	}
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	view := m.View()
	if !strings.Contains(view, "/help to see all the commands") {
		t.Fatalf("view missing footer: %q", view)
	}
	if strings.Contains(view, "enter send ·") {
		t.Fatal("old footer still present")
	}
}

func TestContextMeterOnDone(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.ctxMax = 8192
	m.streaming = true
	m.streamRaw = "Hi"
	updated, _ := m.Update(streamDoneMsg{
		PromptEvalCount: 1000,
		EvalCount:       200,
		TokensPerSec:    40,
	})
	um := updated.(Model)
	if um.CtxUsed() != 1200 {
		t.Fatalf("ctxUsed = %d", um.CtxUsed())
	}
	meter := um.contextMeterView()
	if !strings.Contains(meter, "1.2k") {
		t.Fatalf("meter = %q", meter)
	}
	if !strings.Contains(meter, "8.2k") {
		t.Fatalf("meter max = %q", meter)
	}
}

func TestSetParameterUpdatesCtxMax(t *testing.T) {
	m := newTestModel(t)
	m.textarea = textarea.New()
	m.handleSlash("/set parameter num_ctx 4096")
	if m.CtxMax() != 4096 {
		t.Fatalf("ctxMax = %d", m.CtxMax())
	}
}
