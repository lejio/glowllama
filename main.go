package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/geneni/glowllama/internal/ollama"
	"github.com/geneni/glowllama/internal/ui"
)

const defaultModel = "qwen3-coder:30b"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "glowllama: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	style := flag.String("s", envOr("GLOWLLAMA_STYLE", "dark"), "Glamour style (dark, light, …)")
	width := flag.Int("w", envInt("GLOWLLAMA_WIDTH", 0), "word wrap width (0 = terminal width)")
	host := flag.String("host", envOr("OLLAMA_HOST", "http://localhost:11434"), "Ollama base URL")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: glowllama [flags] [model]\n\n")
		fmt.Fprintf(os.Stderr, "Live Ollama chat with Glamour markdown rendering.\n\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nEnvironment:\n")
		fmt.Fprintf(os.Stderr, "  OLLAMA_HOST     Ollama base URL (default http://localhost:11434)\n")
		fmt.Fprintf(os.Stderr, "  OLLAMA_MODEL    Default model if none is passed\n")
	}
	flag.Parse()

	model := flag.Arg(0)
	if model == "" {
		model = envOr("OLLAMA_MODEL", defaultModel)
	}

	client := ollama.NewClient(*host)
	if err := client.Ping(context.Background()); err != nil {
		return err
	}

	m, err := ui.New(ui.Config{
		Model:  model,
		Style:  *style,
		Width:  *width,
		Host:   *host,
		Client: client,
	})
	if err != nil {
		return err
	}

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = p.Run()
	return err
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
