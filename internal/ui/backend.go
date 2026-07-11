package ui

import (
	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/ollama"
)

// Backend is the chat/model service the TUI uses.
// Prefer chat.Provider; optional capabilities (show, create, tags, ps) are
// type-asserted via chat.AsInspector / AsFactory / AsCatalog / AsRunning.
type Backend = chat.Provider

// Compile-time check that *ollama.Client implements Backend.
var _ Backend = (*ollama.Client)(nil)
