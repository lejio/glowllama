package cli

import (
	"testing"

	"github.com/geneni/glowllama/internal/ollama"
)

func TestParseRunArgs(t *testing.T) {
	tags := []ollama.ModelTag{
		{Name: "qwen3-coder:30b"},
		{Name: "llama3.2:latest"},
	}
	def := "qwen3-coder:30b"

	cases := []struct {
		name   string
		args   []string
		model  string
		prompt string
		tui    bool
	}{
		{"empty", nil, def, "", true},
		{"known model", []string{"llama3.2:latest"}, "llama3.2:latest", "", true},
		{"prompt only", []string{"create a hello world script in Java"}, def, "create a hello world script in Java", false},
		{"model and prompt", []string{"llama3.2:latest", "hi", "there"}, "llama3.2:latest", "hi there", false},
		{"unknown single as prompt", []string{"not-a-model"}, def, "not-a-model", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseRunArgs(tc.args, def, tags)
			if got.Model != tc.model || got.Prompt != tc.prompt || got.TUI != tc.tui {
				t.Fatalf("got %+v, want model=%q prompt=%q tui=%v", got, tc.model, tc.prompt, tc.tui)
			}
		})
	}
}

func TestModelNameKnownLatest(t *testing.T) {
	tags := []ollama.ModelTag{{Name: "llama3.2:latest"}}
	if !ollama.ModelNameKnown("llama3.2", tags) {
		t.Fatal("expected llama3.2 to match llama3.2:latest")
	}
	if ollama.ModelNameKnown("mistral", tags) {
		t.Fatal("unexpected match")
	}
}
