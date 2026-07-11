// Package provider registers built-in chat providers selected via config.
package provider

import (
	"fmt"
	"sort"
	"sync"

	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/ollama"
)

var (
	mu       sync.RWMutex
	builtins = map[string]Factory{}
)

// Factory builds a Provider from host URL / options.
type Factory func(host string) (chat.Provider, error)

func init() {
	Register("ollama", func(host string) (chat.Provider, error) {
		return ollama.NewClient(host), nil
	})
	Register("openai", func(host string) (chat.Provider, error) {
		return NewOpenAIStub(host), nil
	})
}

// Register adds or replaces a built-in provider factory.
func Register(id string, f Factory) {
	if id == "" || f == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	builtins[id] = f
}

// Lookup constructs a provider by id. Empty id defaults to "ollama".
func Lookup(id, host string) (chat.Provider, error) {
	if id == "" {
		id = "ollama"
	}
	mu.RLock()
	f, ok := builtins[id]
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown provider %q (available: %s)", id, joinIDs())
	}
	return f(host)
}

// IDs returns sorted built-in provider ids.
func IDs() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(builtins))
	for id := range builtins {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func joinIDs() string {
	ids := IDs()
	if len(ids) == 0 {
		return "(none)"
	}
	s := ids[0]
	for i := 1; i < len(ids); i++ {
		s += ", " + ids[i]
	}
	return s
}
