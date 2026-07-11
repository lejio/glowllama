package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/geneni/glowllama/agent"
	"github.com/geneni/glowllama/extension"
)

// CommandsFromPacks builds ExtraCommands from declarative extension manifests.
// Each pack command becomes a slash Command whose Run executes EffectiveActions.
func CommandsFromPacks(packs []extension.Pack) []Command {
	var out []Command
	for _, p := range packs {
		for _, c := range p.Manifest.Commands {
			c := c
			actions := c.EffectiveActions()
			usage := c.Usage
			if usage == "" && len(c.Names) > 0 {
				usage = c.Names[0]
			}
			label := c.Label
			if label == "" {
				if c.Notice != "" {
					label = c.Notice
				} else if len(actions) > 0 {
					label = actions[0].Type
				}
			}
			out = append(out, Command{
				Names: append([]string(nil), c.Names...),
				Usage: usage,
				Label: label,
				Run: func(ctx CommandCtx, args []string) CommandResult {
					runActions(ctx, actions, args)
					return CommandResult{}
				},
			})
		}
	}
	return out
}

// RegisterAgentsFromPacks registers agent specs from extension packs into the
// global agent registry (used by /agent).
func RegisterAgentsFromPacks(packs []extension.Pack) {
	for _, p := range packs {
		for _, a := range p.Manifest.Agents {
			agent.Register(agent.Spec{
				ID:    a.ID,
				Label: a.Label,
				Entry: a.Entry,
				Pack:  p.Manifest.ID,
			})
		}
	}
}

// cmdAgent lists registered agents or runs one by id with optional input.
func cmdAgent(ctx CommandCtx, args []string) CommandResult {
	if len(args) == 0 {
		specs := agent.List()
		if len(specs) == 0 {
			ctx.AppendNotice("No agents registered. Drop a pack with agents: into extensions/.")
			return CommandResult{}
		}
		var b strings.Builder
		b.WriteString("Agents:\n")
		for _, s := range specs {
			label := s.Label
			if label == "" {
				label = s.Entry
			}
			fmt.Fprintf(&b, "  %-16s  %s\n", s.ID, label)
		}
		b.WriteString("\nUsage: /agent <id> [input…]")
		ctx.AppendNotice(b.String())
		return CommandResult{}
	}
	id := args[0]
	input := strings.Join(args[1:], " ")
	err := agent.Run(context.Background(), agent.Request{AgentID: id, Input: input}, func(ev agent.Event) error {
		switch ev.Type {
		case "notice", "text":
			if ev.Content != "" {
				ctx.AppendNotice(ev.Content)
			}
		case "error":
			if ev.Err != nil {
				ctx.SetError(ev.Err.Error())
			} else if ev.Content != "" {
				ctx.SetError(ev.Content)
			}
		}
		return nil
	})
	if err != nil {
		ctx.SetError(err.Error())
		ctx.SetNotice("agent failed")
		return CommandResult{}
	}
	ctx.SetNotice("agent " + id)
	return CommandResult{}
}
