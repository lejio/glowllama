// Command smoke exercises streaming chat + Glamour against a local Ollama.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/geneni/glowllama/ollama"
	"github.com/geneni/glowllama/render"
)

func main() {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = "http://localhost:11434"
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "qwen3-coder:30b"
	}

	client := ollama.NewClient(host)
	if err := client.Ping(context.Background()); err != nil {
		fail(err)
	}

	var raw strings.Builder
	err := client.StreamChat(context.Background(), ollama.ChatRequest{
		Model: model,
		Messages: []ollama.Message{
			{Role: "user", Content: "Reply with one short sentence using **bold** markdown."},
		},
	}, func(chunk ollama.Chunk) error {
		raw.WriteString(chunk.Message.Content)
		return nil
	})
	if err != nil {
		fail(err)
	}
	if raw.Len() == 0 {
		fail(fmt.Errorf("empty model response"))
	}

	r, err := render.New(render.Options{Style: "dark", Width: 72})
	if err != nil {
		fail(err)
	}
	out, err := r.Render(raw.String())
	if err != nil {
		fail(err)
	}
	if strings.TrimSpace(out) == "" {
		fail(fmt.Errorf("empty glamour output"))
	}

	fmt.Println("SMOKE_OK")
	fmt.Println("model:", model)
	fmt.Println("raw:", strings.TrimSpace(raw.String()))
	fmt.Println("ansi_bytes:", len(out))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "smoke:", err)
	os.Exit(1)
}
