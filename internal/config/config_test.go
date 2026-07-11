package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/geneni/glowllama/render"
)

func TestDirOverride(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if dir != tmp {
		t.Fatalf("Dir = %q, want %q", dir, tmp)
	}
	td, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if td != filepath.Join(tmp, "themes") {
		t.Fatalf("ThemesDir = %q", td)
	}
}

func TestDirPrefersExistingXDG(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GLOWLLAMA_CONFIG_DIR", "")
	_ = os.Unsetenv("GLOWLLAMA_CONFIG_DIR")

	xdg := filepath.Join(home, ".config", appDirName)
	if err := os.MkdirAll(xdg, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if dir != xdg {
		t.Fatalf("Dir = %q, want existing XDG %q", dir, xdg)
	}
}

func TestEnsureDefaultsSeedsAndDoesNotOverwrite(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	render.ClearThemesForTest()

	if err := EnsureDefaults(); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(tmp, "config.yaml")
	darkPath := filepath.Join(tmp, "themes", "dark.yaml")
	lightPath := filepath.Join(tmp, "themes", "light.yaml")
	for _, p := range []string{cfgPath, darkPath, lightPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing %s: %v", p, err)
		}
	}
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Style != "dark" {
		t.Fatalf("style = %q", f.Style)
	}

	custom := []byte("style: sepia\nwidth: 42\n")
	if err := os.WriteFile(cfgPath, custom, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDefaults(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(custom) {
		t.Fatalf("EnsureDefaults overwrote config: %q", data)
	}

	loaded, errs := LoadUserThemes()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	found := map[string]bool{}
	for _, n := range loaded {
		found[n] = true
	}
	if !found["dark"] || !found["light"] {
		t.Fatalf("loaded = %v", loaded)
	}
}

func TestBundledMatchesRepoThemes(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("Caller failed")
	}
	repoThemes := filepath.Join(filepath.Dir(file), "..", "..", "themes")
	for _, name := range []string{"dark.yaml", "light.yaml"} {
		bundled, err := bundledThemes.ReadFile("bundled/" + name)
		if err != nil {
			t.Fatal(err)
		}
		repo, err := os.ReadFile(filepath.Join(repoThemes, name))
		if err != nil {
			t.Fatal(err)
		}
		// Compare parsed themes, not raw bytes (comments may differ slightly).
		bt, err := render.ParseThemeYAML(bundled, "")
		if err != nil {
			t.Fatal(err)
		}
		rt, err := render.ParseThemeYAML(repo, "")
		if err != nil {
			t.Fatal(err)
		}
		if bt.Name != rt.Name || bt.CodeBG != rt.CodeBG || bt.ChromaName != rt.ChromaName || bt.Chrome != rt.Chrome {
			t.Fatalf("%s drift:\nbundled=%+v\nrepo=%+v", name, bt, rt)
		}
	}
}

func TestLoadConfigAndThemes(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	render.ClearThemesForTest()
	if err := EnsureDefaults(); err != nil {
		t.Fatal(err)
	}
	themes := filepath.Join(tmp, "themes")
	themeBody := []byte(`
name: cfg-theme
base: dark
code_bg: "#abcdef"
chrome:
  title: "42"
`)
	if err := os.WriteFile(filepath.Join(themes, "cfg-theme.yaml"), themeBody, 0o644); err != nil {
		t.Fatal(err)
	}
	cfgBody := []byte("style: cfg-theme\nwidth: 88\n")
	if err := os.WriteFile(filepath.Join(tmp, "config.yaml"), cfgBody, 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, errs := LoadUserThemes()
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	found := false
	for _, n := range loaded {
		if n == "cfg-theme" {
			found = true
		}
	}
	if !found {
		t.Fatalf("loaded = %v", loaded)
	}
	th := render.LookupTheme("cfg-theme")
	if th.Chrome.Title != "42" || th.CodeBG != "#abcdef" {
		t.Fatalf("theme = %+v", th)
	}

	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Style != "cfg-theme" || f.Width != 88 {
		t.Fatalf("config = %+v", f)
	}
}

func TestLoadMissingConfig(t *testing.T) {
	t.Setenv("GLOWLLAMA_CONFIG_DIR", t.TempDir())
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Style != "" || f.Width != 0 {
		t.Fatalf("want zero file, got %+v", f)
	}
}
