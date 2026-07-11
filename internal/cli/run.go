package cli

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/geneni/glowllama/internal/ollama"
	"github.com/geneni/glowllama/internal/render"
	"github.com/geneni/glowllama/internal/ui"
)

// RunParse is the resolved interpretation of `glowllama run` args.
type RunParse struct {
	Model  string
	Prompt string
	TUI    bool
}

// ParseRunArgs applies Ollama-compatible run rules given local model tags.
//
//  0 args → TUI with defaultModel
//  1 arg  → TUI if known model, else one-shot prompt with defaultModel
//  2+     → model + prompt one-shot
func ParseRunArgs(args []string, defaultModel string, tags []ollama.ModelTag) RunParse {
	switch len(args) {
	case 0:
		return RunParse{Model: defaultModel, TUI: true}
	case 1:
		if ollama.ModelNameKnown(args[0], tags) {
			return RunParse{Model: args[0], TUI: true}
		}
		return RunParse{Model: defaultModel, Prompt: args[0], TUI: false}
	default:
		return RunParse{
			Model:  args[0],
			Prompt: strings.Join(args[1:], " "),
			TUI:    false,
		}
	}
}

func cmdRun(cfg Config, args []string) error {
	client, err := newClient(cfg)
	if err != nil {
		return err
	}
	ctx := context.Background()
	tags, err := client.List(ctx)
	if err != nil {
		return err
	}
	parsed := ParseRunArgs(args, defaultModel(), tags)
	if parsed.TUI {
		return RunTUI(cfg, parsed.Model)
	}
	return RunOneShot(cfg, client, parsed.Model, parsed.Prompt)
}

// RunTUI starts the interactive Bubble Tea chat UI.
func RunTUI(cfg Config, model string) error {
	client, err := newClient(cfg)
	if err != nil {
		return err
	}
	m, err := ui.New(ui.Config{
		Model:  model,
		Style:  cfg.Style,
		Width:  cfg.Width,
		Host:   cfg.Host,
		Client: client,
	})
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

// RunOneShot streams a single chat turn and prints Glamour-rendered markdown.
func RunOneShot(cfg Config, client *ollama.Client, model, prompt string) error {
	if strings.TrimSpace(prompt) == "" {
		return fmt.Errorf("prompt is required")
	}
	if client == nil {
		var err error
		client, err = newClient(cfg)
		if err != nil {
			return err
		}
	}

	var raw strings.Builder
	err := client.StreamChat(context.Background(), model, []ollama.Message{
		{Role: "user", Content: prompt},
	}, ollama.ChatOptions{}, func(chunk ollama.Chunk) error {
		raw.WriteString(chunk.Message.Content)
		return nil
	})
	if err != nil {
		return err
	}
	if raw.Len() == 0 {
		return fmt.Errorf("empty model response")
	}

	width := resolveWidth(cfg)
	r, err := render.New(render.Options{Style: cfg.Style, Width: width})
	if err != nil {
		return err
	}
	out, err := r.Render(raw.String())
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(cfg.Stdout, out)
	return nil
}
