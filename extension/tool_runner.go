package extension

import (
	"context"
	"fmt"

	"github.com/geneni/glowllama/agent"
)

// SidecarToolRunner adapts SidecarProcess to agent.ToolRunner so agent.Run
// can dispatch sidecar:<name> entries without depending on package extension
// from agent (avoids an import cycle).
type SidecarToolRunner struct {
	Proc *SidecarProcess
}

// Tool implements agent.ToolRunner by forwarding to SidecarProcess.Tool.
func (r SidecarToolRunner) Tool(ctx context.Context, name, input string, onEvent func(agent.Event) error) error {
	if r.Proc == nil {
		return fmt.Errorf("sidecar: nil process")
	}
	return r.Proc.Tool(ctx, name, input, func(ev ToolEvent) error {
		return onEvent(agent.Event{Type: ev.Type, Content: ev.Content})
	})
}
