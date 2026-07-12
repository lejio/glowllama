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

// sessionFromSeed builds a session from config.yaml defaults.
func sessionFromSeed(seed *SessionSeed) session {
	if seed == nil {
		return newSession()
	}
	opts := map[string]any{}
	for k, v := range seed.Options {
		opts[k] = v
	}
	s := session{
		System:      seed.System,
		Options:     opts,
		Format:      seed.Format,
		Verbose:     seed.Verbose,
		WordWrap:    seed.WordWrap,
		KeepHistory: seed.KeepHistory,
		ThinkLevel:  seed.ThinkLevel,
	}
	if seed.ThinkLevel == "" && seed.Think != nil {
		v := *seed.Think
		s.Think = &v
	}
	return s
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
