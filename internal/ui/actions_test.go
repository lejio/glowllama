package ui

import (
	"strings"
	"testing"

	"github.com/geneni/glowllama/extension"
)

func TestSubstArgs(t *testing.T) {
	if got := substArgs("hello {{args}}", "world"); got != "hello world" {
		t.Fatalf("%q", got)
	}
	if got := substArgs("static", ""); got != "static" {
		t.Fatalf("%q", got)
	}
}

func TestOpenHTTPURLRejectsFile(t *testing.T) {
	if err := openHTTPURL("file:///tmp/x"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCommandsFromPacksActions(t *testing.T) {
	packs := []extension.Pack{{
		Manifest: extension.Manifest{
			ID: "hello",
			Commands: []extension.CommandSpec{{
				Names:  []string{"/hi"},
				Notice: "n1",
				Actions: []extension.ActionSpec{
					{Type: "notice", Text: "n2 {{args}}"},
				},
			}},
		},
	}}
	cmds := CommandsFromPacks(packs)
	if len(cmds) != 1 {
		t.Fatalf("%+v", cmds)
	}
	m := &Model{}
	cmds[0].Run(CommandCtx{m: m}, []string{"arg"})
	if !strings.Contains(m.transcript, "n1") || !strings.Contains(m.transcript, "n2 arg") {
		t.Fatalf("transcript=%q", m.transcript)
	}
}
