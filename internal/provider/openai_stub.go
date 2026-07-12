package provider

import (
	"context"
	"fmt"

	"github.com/geneni/glowllama/chat"
)

// OpenAIStub is a scaffold OpenAI-compatible provider (not yet implemented).
type OpenAIStub struct {
	BaseURL string
}

// NewOpenAIStub returns a stub provider. host is reserved for a future API base URL.
func NewOpenAIStub(host string) *OpenAIStub {
	return &OpenAIStub{BaseURL: host}
}

// ID implements chat.Provider.
func (s *OpenAIStub) ID() string { return "openai" }

// Ping always errors; the stub exists so -provider openai is a clear message
// rather than "unknown provider".
func (s *OpenAIStub) Ping(ctx context.Context) error {
	return fmt.Errorf("openai provider is not implemented yet (scaffold only)")
}

// StreamChat always errors until a real OpenAI-compatible client is wired.
func (s *OpenAIStub) StreamChat(ctx context.Context, req chat.ChatRequest, onChunk func(chat.Chunk) error) error {
	return fmt.Errorf("openai provider is not implemented yet (scaffold only)")
}

var _ chat.Provider = (*OpenAIStub)(nil)
