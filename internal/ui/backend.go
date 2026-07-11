package ui

import (
	"context"

	"github.com/geneni/glowllama/ollama"
)

// Backend is the chat/model service the TUI uses.
// *ollama.Client satisfies this; other providers can implement it later.
type Backend interface {
	StreamChat(ctx context.Context, model string, messages []ollama.Message, opts ollama.ChatOptions, onChunk func(ollama.Chunk) error) error
	Show(ctx context.Context, model string) (*ollama.ShowResponse, error)
	CreateModel(ctx context.Context, name, from, system string, messages []ollama.Message) error
	List(ctx context.Context) ([]ollama.ModelTag, error)
	ListRunning(ctx context.Context) ([]ollama.RunningModel, error)
	HasModel(ctx context.Context, name string) (bool, error)
	IsRunning(ctx context.Context, name string) (bool, error)
	Ping(ctx context.Context) error
}

// Compile-time check that *ollama.Client implements Backend.
var _ Backend = (*ollama.Client)(nil)
