// Package config resolves the user config directory, seeds defaults, and loads
// config.yaml plus theme and extension packs.
//
// Override the root with GLOWLLAMA_CONFIG_DIR (tests and custom layouts).
// EnsureDefaults never overwrites existing files.
//
// See CONFIG.md for the full config.yaml schema and precedence rules.
package config

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geneni/glowllama/extension"
	"github.com/geneni/glowllama/render"
)

const appDirName = "glowllama"

// Bundled dark/light packs seeded into ThemesDir when missing.
//
//go:embed bundled/dark.yaml bundled/light.yaml
var bundledThemes embed.FS

// defaultConfigYAML is written on first run only. Comments document the knobs;
// omitted keys keep Resolve* defaults.
const defaultConfigYAML = `# glowllama config — see CONFIG.md
style: dark
provider: ollama
# host: http://localhost:11434
# model: qwen3-coder:30b
# width: 0
allow_sidecars: false

# session:
#   system: ""
#   verbose: true
#   word_wrap: true
#   keep_history: true
#   format: ""          # or "json"
#   think: null         # true | false
#   think_level: ""     # e.g. "high" (wins over think)
#   options:
#     # temperature: 0.7
#     # num_ctx: 8192

# ui:
#   show_tokens: true
#   show_context: true
#   show_welcome: true
#   show_rules: true
#   user_label: "You"
#   assistant_label: "Assistant"
#   input_placeholder: ""
`

// File is the optional config.yaml schema.
type File struct {
	Style         string      `yaml:"style"`
	Width         int         `yaml:"width"`
	Provider      string      `yaml:"provider"`
	Host          string      `yaml:"host"`  // Ollama / provider base URL
	Model         string      `yaml:"model"` // default model name
	AllowSidecars bool        `yaml:"allow_sidecars"`
	Session       SessionFile `yaml:"session"`
	UI            UIFile      `yaml:"ui"`
}

// SessionFile is the session: block (TUI session defaults; /set overrides live).
type SessionFile struct {
	System      string         `yaml:"system"`
	Verbose     *bool          `yaml:"verbose"`
	WordWrap    *bool          `yaml:"word_wrap"`
	KeepHistory *bool          `yaml:"keep_history"`
	Format      string         `yaml:"format"` // "" or "json"
	Think       *bool          `yaml:"think"`
	ThinkLevel  string         `yaml:"think_level"`
	Options     map[string]any `yaml:"options"`
}

// UIFile is the ui: block (display / chrome text; themes own colors only).
type UIFile struct {
	ShowTokens       *bool  `yaml:"show_tokens"`
	ShowContext      *bool  `yaml:"show_context"`
	ShowWelcome      *bool  `yaml:"show_welcome"`
	ShowRules        *bool  `yaml:"show_rules"`
	UserLabel        string `yaml:"user_label"`
	AssistantLabel   string `yaml:"assistant_label"`
	InputPlaceholder string `yaml:"input_placeholder"`
}

// ResolvedSession is SessionFile with defaults applied.
type ResolvedSession struct {
	System      string
	Verbose     bool
	WordWrap    bool
	KeepHistory bool
	Format      string // "" or "json"
	Think       *bool
	ThinkLevel  string
	Options     map[string]any
}

// ResolvedUI is UIFile with defaults applied.
type ResolvedUI struct {
	ShowTokens       bool
	ShowContext      bool
	ShowWelcome      bool
	ShowRules        bool
	UserLabel        string
	AssistantLabel   string
	InputPlaceholder string // empty → TUI built-in placeholder
}

// ResolveSession applies defaults: verbose/word_wrap/keep_history true;
// think_level wins over think when both are set; format normalized to ""|"json".
func (f File) ResolveSession() ResolvedSession {
	s := f.Session
	out := ResolvedSession{
		System:      s.System,
		Verbose:     boolOr(s.Verbose, true),
		WordWrap:    boolOr(s.WordWrap, true),
		KeepHistory: boolOr(s.KeepHistory, true),
		ThinkLevel:  strings.TrimSpace(s.ThinkLevel),
		Options:     cloneOptions(s.Options),
	}
	format := strings.ToLower(strings.TrimSpace(s.Format))
	if format == "json" {
		out.Format = "json"
	}
	if out.ThinkLevel != "" {
		out.Think = nil
	} else if s.Think != nil {
		v := *s.Think
		out.Think = &v
	}
	return out
}

// ResolveUI applies defaults: all show_* true; labels "You" / "Assistant".
func (f File) ResolveUI() ResolvedUI {
	u := f.UI
	out := ResolvedUI{
		ShowTokens:       boolOr(u.ShowTokens, true),
		ShowContext:      boolOr(u.ShowContext, true),
		ShowWelcome:      boolOr(u.ShowWelcome, true),
		ShowRules:        boolOr(u.ShowRules, true),
		UserLabel:        strings.TrimSpace(u.UserLabel),
		AssistantLabel:   strings.TrimSpace(u.AssistantLabel),
		InputPlaceholder: u.InputPlaceholder,
	}
	if out.UserLabel == "" {
		out.UserLabel = "You"
	}
	if out.AssistantLabel == "" {
		out.AssistantLabel = "Assistant"
	}
	return out
}

func boolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func cloneOptions(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// Dir returns the glowllama config directory.
// GLOWLLAMA_CONFIG_DIR overrides the default (for tests and custom layouts).
//
// Resolution order when the override is unset:
//  1. $HOME/.config/glowllama if that directory already exists (XDG-style; common on macOS too)
//  2. os.UserConfigDir()/glowllama (on macOS: ~/Library/Application Support/glowllama)
func Dir() (string, error) {
	if v := os.Getenv("GLOWLLAMA_CONFIG_DIR"); v != "" {
		return v, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		xdg := filepath.Join(home, ".config", appDirName)
		if st, err := os.Stat(xdg); err == nil && st.IsDir() {
			return xdg, nil
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appDirName), nil
}

// ThemesDir is Dir()/themes.
func ThemesDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "themes"), nil
}

// ExtensionsDir is Dir()/extensions.
func ExtensionsDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "extensions"), nil
}

// ConfigPath is Dir()/config.yaml.
func ConfigPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// EnsureDefaults creates the config dir and seeds config.yaml plus dark/light
// theme packs when missing. Existing files are never overwritten.
func EnsureDefaults() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	themesDir := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		return err
	}
	extDir := filepath.Join(dir, "extensions")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		return err
	}

	cfgPath := filepath.Join(dir, "config.yaml")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if err := os.WriteFile(cfgPath, []byte(defaultConfigYAML), 0o644); err != nil {
			return fmt.Errorf("seed config.yaml: %w", err)
		}
	} else if err != nil {
		return err
	}

	for _, name := range []string{"dark.yaml", "light.yaml"} {
		dest := filepath.Join(themesDir, name)
		if _, err := os.Stat(dest); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		data, err := bundledThemes.ReadFile("bundled/" + name)
		if err != nil {
			return fmt.Errorf("read bundled %s: %w", name, err)
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return fmt.Errorf("seed %s: %w", name, err)
		}
	}
	return nil
}

// Load reads config.yaml if present. Missing file returns zero File and nil error.
func Load() (File, error) {
	path, err := ConfigPath()
	if err != nil {
		return File{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return File{}, nil
		}
		return File{}, err
	}
	var f File
	if err := yaml.Unmarshal(data, &f); err != nil {
		return File{}, fmt.Errorf("config.yaml: %w", err)
	}
	return f, nil
}

// LoadUserThemes registers YAML packs from ThemesDir().
// Returns loaded theme names and non-fatal load errors (caller may warn).
func LoadUserThemes() (loaded []string, errs []error) {
	dir, err := ThemesDir()
	if err != nil {
		return nil, []error{err}
	}
	return render.LoadThemesDir(dir)
}

// LoadUserExtensions loads drop-in packs from ExtensionsDir().
func LoadUserExtensions() (packs []extension.Pack, errs []error) {
	dir, err := ExtensionsDir()
	if err != nil {
		return nil, []error{err}
	}
	return extension.LoadDir(dir)
}
