// Package agent defines agent/tool runner stubs for extension packs.
//
// Specs are registered from extension.yaml; Run dispatches by Spec.Entry:
// builtin:echo (default stub) or sidecar:<tool> via a pack-bound ToolRunner.
// Sidecar runners are only available when the CLI trust gate registered them.
package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Tool is a callable capability an agent may invoke (scaffold for future use).
type Tool interface {
	Name() string
	Description() string
	Run(ctx context.Context, input string) (string, error)
}

// Request is an agent invocation from a slash command or recipe.
type Request struct {
	AgentID string
	Input   string
}

// Event is a streamed agent progress unit.
type Event struct {
	Type    string // "notice", "text", "done", "error"
	Content string
	Err     error
}

// Runner executes an agent recipe.
type Runner interface {
	Run(ctx context.Context, req Request, onEvent func(Event) error) error
}

// ToolRunner invokes a named sidecar tool (op=tool on the pack binary).
type ToolRunner interface {
	Tool(ctx context.Context, name, input string, onEvent func(Event) error) error
}

// Spec is registered agent metadata from an extension pack.
type Spec struct {
	ID    string
	Label string
	Entry string
	Pack  string // extension id; used to look up the sidecar ToolRunner
}

var (
	mu          sync.RWMutex
	specs       = map[string]Spec{}
	toolRunners = map[string]ToolRunner{} // pack id → runner
)

// Register adds or replaces an agent spec.
func Register(s Spec) {
	if s.ID == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	specs[s.ID] = s
}

// RegisterToolRunner binds a pack id to a sidecar tool runner.
func RegisterToolRunner(packID string, r ToolRunner) {
	if packID == "" || r == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	toolRunners[packID] = r
}

// ClearForTest empties the registry (tests only).
func ClearForTest() {
	mu.Lock()
	defer mu.Unlock()
	specs = map[string]Spec{}
	toolRunners = map[string]ToolRunner{}
}

// List returns registered agents.
func List() []Spec {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Spec, 0, len(specs))
	for _, s := range specs {
		out = append(out, s)
	}
	return out
}

// Lookup returns a registered agent.
func Lookup(id string) (Spec, bool) {
	mu.RLock()
	defer mu.RUnlock()
	s, ok := specs[id]
	return s, ok
}

// LookupToolRunner returns the sidecar tool runner for a pack (tests / diagnostics).
func LookupToolRunner(packID string) (ToolRunner, bool) {
	mu.RLock()
	defer mu.RUnlock()
	r, ok := toolRunners[packID]
	return r, ok
}

// Run dispatches by Spec.Entry: builtin:echo (default) or sidecar:<name>.
func Run(ctx context.Context, req Request, onEvent func(Event) error) error {
	spec, ok := Lookup(req.AgentID)
	if !ok && req.AgentID != "" {
		return fmt.Errorf("unknown agent %q", req.AgentID)
	}
	entry := strings.TrimSpace(spec.Entry)
	if entry == "" {
		entry = "builtin:echo"
	}
	switch {
	case entry == "builtin:echo":
		return EchoRunner{}.Run(ctx, req, onEvent)
	case strings.HasPrefix(entry, "builtin:"):
		return fmt.Errorf("unknown builtin agent entry %q", entry)
	case strings.HasPrefix(entry, "sidecar:"):
		name := strings.TrimPrefix(entry, "sidecar:")
		if name == "" {
			return fmt.Errorf("sidecar agent entry needs a tool name")
		}
		mu.RLock()
		r := toolRunners[spec.Pack]
		mu.RUnlock()
		if r == nil {
			return fmt.Errorf("agent %q: sidecar not available (enable allow_sidecars and set a matching sidecar_sha256)", req.AgentID)
		}
		if err := onEvent(Event{Type: "notice", Content: fmt.Sprintf("agent %s", req.AgentID)}); err != nil {
			return err
		}
		return r.Tool(ctx, name, req.Input, onEvent)
	default:
		return fmt.Errorf("unsupported agent entry %q", entry)
	}
}

// EchoRunner is a stub that echoes input as a notice + text (no sidecar).
type EchoRunner struct{}

// Run implements Runner for the builtin:echo entry.
func (EchoRunner) Run(ctx context.Context, req Request, onEvent func(Event) error) error {
	_ = ctx
	msg := req.Input
	if msg == "" {
		msg = "(empty)"
	}
	if err := onEvent(Event{Type: "notice", Content: fmt.Sprintf("agent %s", req.AgentID)}); err != nil {
		return err
	}
	if err := onEvent(Event{Type: "text", Content: msg}); err != nil {
		return err
	}
	return onEvent(Event{Type: "done"})
}
