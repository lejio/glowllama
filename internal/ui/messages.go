package ui

import "github.com/geneni/glowllama/internal/ollama"

// streamTokenMsg is a content or thinking delta from the assistant stream.
type streamTokenMsg struct {
	Content  string
	Thinking string
}

// streamDoneMsg signals the stream finished successfully.
type streamDoneMsg struct {
	PromptEvalCount int
	EvalCount       int
	EvalDuration    int64
	TokensPerSec    float64
}

// streamErrMsg signals a stream or request failure.
type streamErrMsg struct {
	Err error
}

// streamCancelMsg is sent after the user cancels an in-flight generation.
type streamCancelMsg struct{}

// chatHistoryMsg carries the messages to send (for tests / introspection).
type chatHistoryMsg struct {
	Messages []ollama.Message
}
