// Package chat defines neutral chat types and provider interfaces
// shared by Ollama, cloud backends, and extension sidecars.
package chat

import "context"

// Message is a single chat turn.
type Message struct {
	Role     string `json:"role"`
	Content  string `json:"content"`
	Thinking string `json:"thinking,omitempty"`
}

// Chunk is one streaming response unit.
type Chunk struct {
	Model   string  `json:"model"`
	Message Message `json:"message"`
	Done    bool    `json:"done"`
	Error   string  `json:"error,omitempty"`

	PromptEvalCount int   `json:"prompt_eval_count,omitempty"`
	EvalCount       int   `json:"eval_count,omitempty"`
	EvalDuration    int64 `json:"eval_duration,omitempty"`
}

// TokensPerSecond returns the reported generation rate, or 0 if unavailable.
func (c Chunk) TokensPerSecond() float64 {
	if c.EvalCount <= 0 || c.EvalDuration <= 0 {
		return 0
	}
	secs := float64(c.EvalDuration) / 1e9
	if secs <= 0 {
		return 0
	}
	return float64(c.EvalCount) / secs
}

// ChatOptions are optional fields for a chat request.
type ChatOptions struct {
	Options map[string]any // provider-specific (e.g. Ollama temperature, num_ctx)
	Format  string         // "" or "json"
	Think   any            // bool or string level; nil omitted from JSON
}

// ChatRequest is a streaming chat call.
type ChatRequest struct {
	Model    string
	Messages []Message
	Options  ChatOptions
}

// ModelInfo is a catalog entry from a provider.
type ModelInfo struct {
	Name       string `json:"name"`
	Model      string `json:"model"`
	Size       int64  `json:"size"`
	Digest     string `json:"digest"`
	ModifiedAt string `json:"modified_at"`
}

// RunningModel is a currently loaded model (provider-specific).
type RunningModel struct {
	Name      string `json:"name"`
	Model     string `json:"model"`
	Size      int64  `json:"size"`
	SizeVRAM  int64  `json:"size_vram"`
	ExpiresAt string `json:"expires_at"`
}

// ShowInfo is model metadata used by slash commands and context metering.
type ShowInfo struct {
	License    string         `json:"license"`
	Modelfile  string         `json:"modelfile"`
	Parameters string         `json:"parameters"`
	Template   string         `json:"template"`
	System     string         `json:"system"`
	Details    map[string]any `json:"details"`
	ModelInfo  map[string]any `json:"model_info"`
}

// Provider is the core chat/model service.
type Provider interface {
	ID() string
	Ping(ctx context.Context) error
	StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk) error) error
}

// ModelCatalog lists available models.
type ModelCatalog interface {
	List(ctx context.Context) ([]ModelInfo, error)
	HasModel(ctx context.Context, name string) (bool, error)
}

// ModelInspector fetches model metadata.
type ModelInspector interface {
	Show(ctx context.Context, model string) (*ShowInfo, error)
}

// RunningModels lists models currently loaded in memory.
type RunningModels interface {
	ListRunning(ctx context.Context) ([]RunningModel, error)
	IsRunning(ctx context.Context, name string) (bool, error)
}

// ModelFactory creates derived models (e.g. Ollama /save).
type ModelFactory interface {
	CreateModel(ctx context.Context, name, from, system string, messages []Message) error
}
