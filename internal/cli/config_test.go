package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geneni/glowllama/render"
)

func TestParseGlobalSeedsDefaults(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	t.Setenv("GLOWLLAMA_STYLE", "")
	t.Setenv("GLOWLLAMA_WIDTH", "")
	t.Setenv("GLOWLLAMA_PROVIDER", "")
	render.ClearThemesForTest()

	cfg, rest, err := parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v", rest)
	}
	if cfg.Style != "dark" {
		t.Fatalf("Style = %q, want dark from seeded config", cfg.Style)
	}
	if cfg.Provider != "ollama" {
		t.Fatalf("Provider = %q", cfg.Provider)
	}
	if _, err := os.Stat(filepath.Join(tmp, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "extensions")); err != nil {
		t.Fatal(err)
	}
	if Lookup := render.LookupTheme("dark"); Lookup.Name != "dark" || Lookup.Chrome.Title == "" {
		t.Fatalf("dark not registered: %+v", Lookup)
	}
	if Lookup := render.LookupTheme("light"); Lookup.Name != "light" {
		t.Fatalf("light not registered: %+v", Lookup)
	}
}

func TestParseGlobalLoadsExtensionPack(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	t.Setenv("GLOWLLAMA_STYLE", "")
	t.Setenv("GLOWLLAMA_WIDTH", "")
	t.Setenv("GLOWLLAMA_PROVIDER", "")
	render.ClearThemesForTest()

	pack := filepath.Join(tmp, "extensions", "hello")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(`
api_version: 1
id: hello
name: Hello
commands:
  - names: ["/hello"]
    usage: "/hello"
    label: hi
    notice: "hello from pack"
agents:
  - id: echo
    label: Echo
    entry: builtin:echo
`)
	if err := os.WriteFile(filepath.Join(pack, "extension.yaml"), body, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, _, err := parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != "ollama" {
		t.Fatalf("Provider = %q", cfg.Provider)
	}
	if len(cfg.Packs) != 1 || cfg.Packs[0].Manifest.ID != "hello" {
		t.Fatalf("Packs = %+v", cfg.Packs)
	}
	if len(cfg.ExtraCommands) != 1 {
		t.Fatalf("ExtraCommands = %+v", cfg.ExtraCommands)
	}

	var out bytes.Buffer
	cfg.Stdout = &out
	if err := cmdExtensionList(cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "hello") {
		t.Fatalf("list output = %q", out.String())
	}
}

func TestParseGlobalConfigAndFlagOverride(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	t.Setenv("GLOWLLAMA_STYLE", "")
	t.Setenv("GLOWLLAMA_WIDTH", "")
	render.ClearThemesForTest()

	if err := os.MkdirAll(filepath.Join(tmp, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := parseGlobal(nil) // seeds dark
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg

	if err := os.WriteFile(filepath.Join(tmp, "themes", "cli-sepia.yaml"), []byte(`
name: cli-sepia
base: dark
code_bg: "#2b241c"
chrome:
  title: "180"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "config.yaml"), []byte("style: cli-sepia\nwidth: 77\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	render.ClearThemesForTest()

	cfg, rest, err := parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v", rest)
	}
	if cfg.Style != "cli-sepia" {
		t.Fatalf("Style from config = %q", cfg.Style)
	}
	if cfg.Width != 77 {
		t.Fatalf("Width from config = %d", cfg.Width)
	}

	cfg, _, err = parseGlobal([]string{"-s", "dark", "-w", "50"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Style != "dark" || cfg.Width != 50 {
		t.Fatalf("flag override: style=%q width=%d", cfg.Style, cfg.Width)
	}
}

func TestParseGlobalEnvOverridesConfig(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	render.ClearThemesForTest()
	cfg, _, err := parseGlobal(nil) // seed
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg
	if err := os.WriteFile(filepath.Join(tmp, "config.yaml"), []byte("style: from-file\nwidth: 10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GLOWLLAMA_STYLE", "from-env")
	t.Setenv("GLOWLLAMA_WIDTH", "20")
	render.ClearThemesForTest()

	cfg, _, err = parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Style != "from-env" || cfg.Width != 20 {
		t.Fatalf("env override: %+v", cfg)
	}
}

func TestParseGlobalHostModelSessionUI(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	t.Setenv("GLOWLLAMA_STYLE", "")
	t.Setenv("GLOWLLAMA_WIDTH", "")
	t.Setenv("GLOWLLAMA_PROVIDER", "")
	t.Setenv("OLLAMA_HOST", "")
	t.Setenv("OLLAMA_MODEL", "")
	_ = os.Unsetenv("OLLAMA_HOST")
	_ = os.Unsetenv("OLLAMA_MODEL")
	render.ClearThemesForTest()

	if err := os.MkdirAll(filepath.Join(tmp, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := parseGlobal(nil); err != nil { // seed
		t.Fatal(err)
	}
	body := []byte(`
style: dark
host: http://cfg-host:11434
model: from-config:7b
session:
  system: "sys"
  verbose: false
  options:
    num_ctx: 2048
ui:
  show_tokens: false
  show_context: false
  user_label: Human
  assistant_label: Agent
`)
	if err := os.WriteFile(filepath.Join(tmp, "config.yaml"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	render.ClearThemesForTest()

	cfg, _, err := parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "http://cfg-host:11434" {
		t.Fatalf("Host = %q", cfg.Host)
	}
	if cfg.Model != "from-config:7b" {
		t.Fatalf("Model = %q", cfg.Model)
	}
	if cfg.Session.System != "sys" || cfg.Session.Verbose {
		t.Fatalf("Session = %+v", cfg.Session)
	}
	if cfg.UI.ShowTokens || cfg.UI.ShowContext {
		t.Fatalf("UI = %+v", cfg.UI)
	}
	if cfg.UI.UserLabel != "Human" || cfg.UI.AssistantLabel != "Agent" {
		t.Fatalf("labels = %+v", cfg.UI)
	}

	t.Setenv("OLLAMA_HOST", "http://env-host:1")
	t.Setenv("OLLAMA_MODEL", "from-env")
	render.ClearThemesForTest()
	cfg, _, err = parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "http://env-host:1" || cfg.Model != "from-env" {
		t.Fatalf("env override host/model: host=%q model=%q", cfg.Host, cfg.Model)
	}

	cfg, _, err = parseGlobal([]string{"-host", "http://flag-host:2"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "http://flag-host:2" {
		t.Fatalf("flag host = %q", cfg.Host)
	}
	if cfg.Model != "from-env" {
		t.Fatalf("model should stay from env, got %q", cfg.Model)
	}
}

