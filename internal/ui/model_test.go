package ui

import (
	"testing"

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

type errTest string

func (e errTest) Error() string { return string(e) }
