package ui

// session holds Ollama-compatible interactive settings.
type session struct {
	System      string
	Options     map[string]any
	Format      string // "" or "json"
	Verbose     bool
	Think       *bool
	ThinkLevel  string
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

func (s session) chatThink() any {
	if s.ThinkLevel != "" {
		return s.ThinkLevel
	}
	if s.Think != nil {
		return *s.Think
	}
	return nil
}
