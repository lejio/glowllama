package ui_test

import (
	"testing"

	"github.com/geneni/glowllama/agent"
	"github.com/geneni/glowllama/extension"
	"github.com/geneni/glowllama/internal/ui"
)

func TestCommandsFromPacks(t *testing.T) {
	agent.ClearForTest()
	packs := []extension.Pack{{
		Manifest: extension.Manifest{
			ID: "hello",
			Commands: []extension.CommandSpec{{
				Names:  []string{"/hello"},
				Usage:  "/hello",
				Label:  "hi",
				Notice: "hello from pack",
			}},
			Agents: []extension.AgentSpec{{
				ID: "echo", Label: "Echo", Entry: "builtin:echo",
			}},
		},
	}}
	cmds := ui.CommandsFromPacks(packs)
	if len(cmds) != 1 || cmds[0].Names[0] != "/hello" {
		t.Fatalf("%+v", cmds)
	}
	ui.RegisterAgentsFromPacks(packs)
	if _, ok := agent.Lookup("echo"); !ok {
		t.Fatal("agent not registered")
	}
}
