package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func boolPtr(v bool) *bool { return &v }

func TestResolveUIDefaults(t *testing.T) {
	got := File{}.ResolveUI()
	if !got.ShowTokens || !got.ShowContext || !got.ShowWelcome || !got.ShowRules {
		t.Fatalf("show_* defaults: %+v", got)
	}
	if got.UserLabel != "You" || got.AssistantLabel != "Assistant" {
		t.Fatalf("labels: %+v", got)
	}
	if got.InputPlaceholder != "" {
		t.Fatalf("placeholder = %q", got.InputPlaceholder)
	}
}

func TestResolveUITable(t *testing.T) {
	tests := []struct {
		name string
		ui   UIFile
		want ResolvedUI
	}{
		{
			name: "all false",
			ui: UIFile{
				ShowTokens:  boolPtr(false),
				ShowContext: boolPtr(false),
				ShowWelcome: boolPtr(false),
				ShowRules:   boolPtr(false),
			},
			want: ResolvedUI{
				ShowTokens: false, ShowContext: false, ShowWelcome: false, ShowRules: false,
				UserLabel: "You", AssistantLabel: "Assistant",
			},
		},
		{
			name: "custom labels",
			ui: UIFile{
				UserLabel: "Me", AssistantLabel: "Bot", InputPlaceholder: "type here",
			},
			want: ResolvedUI{
				ShowTokens: true, ShowContext: true, ShowWelcome: true, ShowRules: true,
				UserLabel: "Me", AssistantLabel: "Bot", InputPlaceholder: "type here",
			},
		},
		{
			name: "empty labels become defaults",
			ui:   UIFile{UserLabel: "  ", AssistantLabel: ""},
			want: ResolvedUI{
				ShowTokens: true, ShowContext: true, ShowWelcome: true, ShowRules: true,
				UserLabel: "You", AssistantLabel: "Assistant",
			},
		},
		{
			name: "partial bools",
			ui:   UIFile{ShowTokens: boolPtr(false)},
			want: ResolvedUI{
				ShowTokens: false, ShowContext: true, ShowWelcome: true, ShowRules: true,
				UserLabel: "You", AssistantLabel: "Assistant",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := File{UI: tt.ui}.ResolveUI()
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestResolveSessionDefaults(t *testing.T) {
	got := File{}.ResolveSession()
	if !got.Verbose || !got.WordWrap || !got.KeepHistory {
		t.Fatalf("bool defaults: %+v", got)
	}
	if got.System != "" || got.Format != "" || got.ThinkLevel != "" || got.Think != nil {
		t.Fatalf("empty defaults: %+v", got)
	}
	if got.Options == nil || len(got.Options) != 0 {
		t.Fatalf("options = %#v", got.Options)
	}
}

func TestResolveSessionTable(t *testing.T) {
	tests := []struct {
		name  string
		s     SessionFile
		check func(t *testing.T, got ResolvedSession)
	}{
		{
			name: "all false",
			s: SessionFile{
				Verbose: boolPtr(false), WordWrap: boolPtr(false), KeepHistory: boolPtr(false),
			},
			check: func(t *testing.T, got ResolvedSession) {
				if got.Verbose || got.WordWrap || got.KeepHistory {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name: "system format options",
			s: SessionFile{
				System:  "be brief",
				Format:  "JSON",
				Options: map[string]any{"num_ctx": 4096, "temperature": 0.2},
			},
			check: func(t *testing.T, got ResolvedSession) {
				if got.System != "be brief" || got.Format != "json" {
					t.Fatalf("%+v", got)
				}
				if got.Options["num_ctx"] != 4096 {
					t.Fatalf("options = %#v", got.Options)
				}
			},
		},
		{
			name: "invalid format cleared",
			s:    SessionFile{Format: "xml"},
			check: func(t *testing.T, got ResolvedSession) {
				if got.Format != "" {
					t.Fatalf("format = %q", got.Format)
				}
			},
		},
		{
			name: "think bool",
			s:    SessionFile{Think: boolPtr(true)},
			check: func(t *testing.T, got ResolvedSession) {
				if got.Think == nil || !*got.Think || got.ThinkLevel != "" {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name: "think_level wins over think",
			s:    SessionFile{Think: boolPtr(false), ThinkLevel: " high "},
			check: func(t *testing.T, got ResolvedSession) {
				if got.ThinkLevel != "high" || got.Think != nil {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name: "options cloned",
			s:    SessionFile{Options: map[string]any{"a": 1}},
			check: func(t *testing.T, got ResolvedSession) {
				got.Options["a"] = 99
				again := File{Session: SessionFile{Options: map[string]any{"a": 1}}}.ResolveSession()
				if again.Options["a"] != 1 {
					t.Fatal("ResolveSession mutated input")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, File{Session: tt.s}.ResolveSession())
		})
	}
}

func optionInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func TestLoadNestedConfigYAML(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	body := []byte(`
style: dark
host: http://example:11434
model: custom:tag
allow_sidecars: true
session:
  system: "hi"
  verbose: false
  format: json
  think_level: high
  options:
    num_ctx: 8192
    temperature: 0.5
ui:
  show_tokens: false
  show_context: false
  user_label: Me
  assistant_label: Llama
  input_placeholder: "prompt…"
`)
	if err := os.WriteFile(filepath.Join(tmp, "config.yaml"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Host != "http://example:11434" || f.Model != "custom:tag" || !f.AllowSidecars {
		t.Fatalf("connection: %+v", f)
	}
	sess := f.ResolveSession()
	if sess.System != "hi" || sess.Verbose || sess.Format != "json" || sess.ThinkLevel != "high" {
		t.Fatalf("session: %+v", sess)
	}
	if optionInt(sess.Options["num_ctx"]) != 8192 {
		t.Fatalf("num_ctx = %#v", sess.Options["num_ctx"])
	}
	ui := f.ResolveUI()
	if ui.ShowTokens || ui.ShowContext || ui.UserLabel != "Me" || ui.AssistantLabel != "Llama" {
		t.Fatalf("ui: %+v", ui)
	}
	if ui.InputPlaceholder != "prompt…" {
		t.Fatalf("placeholder = %q", ui.InputPlaceholder)
	}
}

func TestEnsureDefaultsSeedMentionsUI(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	if err := EnsureDefaults(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(tmp, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{"style: dark", "allow_sidecars: false", "show_tokens", "session:"} {
		if !strings.Contains(s, want) {
			t.Fatalf("seed missing %q:\n%s", want, s)
		}
	}
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Style != "dark" || f.Provider != "ollama" {
		t.Fatalf("loaded seed: %+v", f)
	}
	ui := f.ResolveUI()
	if !ui.ShowTokens || ui.UserLabel != "You" {
		t.Fatalf("resolve from seed: %+v", ui)
	}
}
