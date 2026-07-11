package ui

// session holds Ollama-compatible interactive settings for the TUI turn.
type session struct {
	System      string
	Options     map[string]any
	Format      string // "" or "json"
	Verbose     bool
	Think       *bool  // nil = unset; used when ThinkLevel is empty
	ThinkLevel  string // non-empty wins over Think (e.g. "high")
	WordWrap    bool
	KeepHistory bool
}

func newSession() session {
	return session{
		Options:     map[string]any{},
		Verbose:     true,
		WordWrap:    true,
		KeepHistory: true,
	}
}

// chatThink is the value for ChatOptions.Think: level string, bool, or nil.
func (s session) chatThink() any {
	if s.ThinkLevel != "" {
		return s.ThinkLevel
	}
	if s.Think != nil {
		return *s.Think
	}
	return nil
}
