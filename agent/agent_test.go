package agent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/geneni/glowllama/agent"
)

type fakeToolRunner struct {
	calls []string
}

func (f *fakeToolRunner) Tool(ctx context.Context, name, input string, onEvent func(agent.Event) error) error {
	_ = ctx
	f.calls = append(f.calls, name+":"+input)
	if err := onEvent(agent.Event{Type: "text", Content: "out:" + input}); err != nil {
		return err
	}
	return onEvent(agent.Event{Type: "done"})
}

func TestRunBuiltinEcho(t *testing.T) {
	agent.ClearForTest()
	agent.Register(agent.Spec{ID: "echo", Entry: "builtin:echo", Pack: "p"})
	var parts []string
	err := agent.Run(context.Background(), agent.Request{AgentID: "echo", Input: "hi"}, func(ev agent.Event) error {
		if ev.Content != "" {
			parts = append(parts, ev.Content)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(parts, "|")
	if !strings.Contains(joined, "hi") {
		t.Fatalf("%q", joined)
	}
}

func TestRunSidecarTool(t *testing.T) {
	agent.ClearForTest()
	fake := &fakeToolRunner{}
	agent.RegisterToolRunner("mypack", fake)
	agent.Register(agent.Spec{ID: "sum", Entry: "sidecar:run", Pack: "mypack"})
	var texts []string
	err := agent.Run(context.Background(), agent.Request{AgentID: "sum", Input: "2+2"}, func(ev agent.Event) error {
		if ev.Type == "text" {
			texts = append(texts, ev.Content)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 || fake.calls[0] != "run:2+2" {
		t.Fatalf("calls=%v", fake.calls)
	}
	if len(texts) != 1 || texts[0] != "out:2+2" {
		t.Fatalf("texts=%v", texts)
	}
}

func TestRunSidecarMissingRunner(t *testing.T) {
	agent.ClearForTest()
	agent.Register(agent.Spec{ID: "sum", Entry: "sidecar:run", Pack: "mypack"})
	err := agent.Run(context.Background(), agent.Request{AgentID: "sum", Input: "x"}, func(agent.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "allow_sidecars") {
		t.Fatalf("err=%v", err)
	}
}

func TestRunUnknownBuiltin(t *testing.T) {
	agent.ClearForTest()
	agent.Register(agent.Spec{ID: "x", Entry: "builtin:other", Pack: "p"})
	err := agent.Run(context.Background(), agent.Request{AgentID: "x"}, func(agent.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "unknown builtin") {
		t.Fatalf("err=%v", err)
	}
}

func TestRunUnknownAgent(t *testing.T) {
	agent.ClearForTest()
	err := agent.Run(context.Background(), agent.Request{AgentID: "nope"}, func(agent.Event) error { return nil })
	if err == nil {
		t.Fatal("expected error")
	}
}
