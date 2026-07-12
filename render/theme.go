package render

import (
	"sort"
	"sync"

	"github.com/charmbracelet/glamour/ansi"
)

// Chrome is TUI chrome colors (ANSI-256 index or #RRGGBB).
// Empty fields inherit from the registered "dark" theme when merged so packs
// only need to override the slots they care about.
type Chrome struct {
	Title            string // "glowllama" brand
	Status           string // model line, notices, status
	User             string // "You" label
	Assistant        string // "Assistant" label
	Error            string
	Help             string // /help and slash notices
	Rule             string // divider
	Suggest          string
	SuggestActive    string
	Spinner          string
	Meter            string
	MeterWarn        string
	InputBG          string // input row background
	InputPrompt      string
	InputPlaceholder string
	InputText        string // focused text fg (optional; empty = terminal default)
	InputBlurPrompt  string
	InputBlurText    string
}

// Theme describes a named markdown + TUI chrome style (loaded from YAML).
type Theme struct {
	Name        string
	StyleConfig ansi.StyleConfig
	CodeBG      string
	ChromaName  string // Chroma style id used for fenced code panels
	Chrome      Chrome
}

var (
	themeMu sync.RWMutex
	themes  = map[string]Theme{}
)

// glamourBase returns Glamour StyleConfig + default code panel BG for YAML base:.
// This is markdown-only; chrome comes from theme YAML packs.
func glamourBase(name string) (ansi.StyleConfig, string) {
	switch name {
	case "light":
		return enhancedLightStyle(), codeBGLight
	default:
		return enhancedDarkStyle(), codeBGDark
	}
}

// mergeChrome fills empty fields in c from base.
func mergeChrome(c, base Chrome) Chrome {
	if c.Title == "" {
		c.Title = base.Title
	}
	if c.Status == "" {
		c.Status = base.Status
	}
	if c.User == "" {
		c.User = base.User
	}
	if c.Assistant == "" {
		c.Assistant = base.Assistant
	}
	if c.Error == "" {
		c.Error = base.Error
	}
	if c.Help == "" {
		c.Help = base.Help
	}
	if c.Rule == "" {
		c.Rule = base.Rule
	}
	if c.Suggest == "" {
		c.Suggest = base.Suggest
	}
	if c.SuggestActive == "" {
		c.SuggestActive = base.SuggestActive
	}
	if c.Spinner == "" {
		c.Spinner = base.Spinner
	}
	if c.Meter == "" {
		c.Meter = base.Meter
	}
	if c.MeterWarn == "" {
		c.MeterWarn = base.MeterWarn
	}
	if c.InputBG == "" {
		c.InputBG = base.InputBG
	}
	if c.InputPrompt == "" {
		c.InputPrompt = base.InputPrompt
	}
	if c.InputPlaceholder == "" {
		c.InputPlaceholder = base.InputPlaceholder
	}
	// InputText may intentionally stay empty (no explicit fg).
	if c.InputBlurPrompt == "" {
		c.InputBlurPrompt = base.InputBlurPrompt
	}
	if c.InputBlurText == "" {
		c.InputBlurText = base.InputBlurText
	}
	return c
}

// RegisterTheme adds or replaces a named theme.
// Empty Chrome fields are filled from the registered "dark" theme when present.
func RegisterTheme(t Theme) {
	if t.Name == "" {
		return
	}
	themeMu.Lock()
	defer themeMu.Unlock()
	if d, ok := themes["dark"]; ok {
		t.Chrome = mergeChrome(t.Chrome, d.Chrome)
	}
	themes[t.Name] = t
}

func registerThemeRawLocked(t Theme) {
	themes[t.Name] = t
}

// ThemeNames returns registered theme names in sorted order.
func ThemeNames() []string {
	themeMu.RLock()
	defer themeMu.RUnlock()
	names := make([]string, 0, len(themes))
	for n := range themes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// LookupTheme returns a registered theme. Unknown names (and "" / "auto") fall back to dark.
func LookupTheme(name string) Theme {
	return lookupTheme(name)
}

func lookupTheme(name string) Theme {
	if name == "" || name == "auto" {
		name = "dark"
	}
	themeMu.RLock()
	defer themeMu.RUnlock()
	if t, ok := themes[name]; ok {
		if d, ok := themes["dark"]; ok {
			t.Chrome = mergeChrome(t.Chrome, d.Chrome)
		}
		return t
	}
	if t, ok := themes["dark"]; ok {
		return t
	}
	return Theme{}
}

// themeRegistered reports whether name is in the registry.
func themeRegistered(name string) bool {
	if name == "" || name == "auto" {
		name = "dark"
	}
	themeMu.RLock()
	defer themeMu.RUnlock()
	_, ok := themes[name]
	return ok
}

// ClearThemesForTest empties the registry (tests only).
func ClearThemesForTest() {
	themeMu.Lock()
	defer themeMu.Unlock()
	themes = map[string]Theme{}
}
