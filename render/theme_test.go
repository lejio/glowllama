package render

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/glamour/styles"
)

func themesDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "themes")
}

func loadRepoThemes(t *testing.T) {
	t.Helper()
	// Reload every time so tests that ClearThemesForTest still work.
	loaded, errs := LoadThemesDir(themesDir(t))
	if len(errs) != 0 {
		t.Fatalf("LoadThemesDir: %v", errs)
	}
	if len(loaded) < 2 {
		t.Fatalf("expected dark+light loaded, got %v", loaded)
	}
}

func TestLoadRepoThemes(t *testing.T) {
	ClearThemesForTest()
	loaded, errs := LoadThemesDir(themesDir(t))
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
	if LookupTheme("dark").Chrome.Title != "212" {
		t.Fatalf("dark chrome: %+v", LookupTheme("dark").Chrome)
	}
	if LookupTheme("light").Chrome.InputBG != "255" {
		t.Fatalf("light chrome: %+v", LookupTheme("light").Chrome)
	}
}

func TestRegisterTheme(t *testing.T) {
	loadRepoThemes(t)
	cfg := styles.DarkStyleConfig
	applyCodeBackground(&cfg, "#112233")
	RegisterTheme(Theme{
		Name:        "custom-test-theme",
		StyleConfig: cfg,
		CodeBG:      "#112233",
		ChromaName:  "glowllama-custom-test",
	})
	defer func() {
		themeMu.Lock()
		delete(themes, "custom-test-theme")
		themeMu.Unlock()
	}()

	th := lookupTheme("custom-test-theme")
	if th.Name != "custom-test-theme" {
		t.Fatalf("lookupTheme: got %#v", th)
	}
	if th.CodeBG != "#112233" {
		t.Fatalf("CodeBG: got %q", th.CodeBG)
	}

	md, err := New(Options{Style: "custom-test-theme", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	if md.bg != "#112233" {
		t.Fatalf("renderer bg: got %q", md.bg)
	}
	if md.theme != "glowllama-custom-test" {
		t.Fatalf("renderer theme: got %q", md.theme)
	}
	out, err := md.Render("**hi**")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatal("expected non-empty render")
	}
}

func TestLookupThemeUnknownFallsBackToDark(t *testing.T) {
	loadRepoThemes(t)
	th := LookupTheme("not-a-real-theme-xyz")
	if th.Name != "dark" {
		t.Fatalf("expected dark fallback, got %q", th.Name)
	}
	if themeRegistered("not-a-real-theme-xyz") {
		t.Fatal("unknown theme should not be registered")
	}
}

func TestChromeMergeOnRegister(t *testing.T) {
	loadRepoThemes(t)
	cfg := styles.DarkStyleConfig
	RegisterTheme(Theme{
		Name:        "partial-chrome-theme",
		StyleConfig: cfg,
		CodeBG:      "#000000",
		ChromaName:  "glowllama-partial-chrome",
		Chrome: Chrome{
			Title:   "99",
			InputBG: "233",
		},
	})
	defer func() {
		themeMu.Lock()
		delete(themes, "partial-chrome-theme")
		themeMu.Unlock()
	}()

	th := LookupTheme("partial-chrome-theme")
	if th.Chrome.Title != "99" {
		t.Fatalf("Title = %q", th.Chrome.Title)
	}
	if th.Chrome.InputBG != "233" {
		t.Fatalf("InputBG = %q", th.Chrome.InputBG)
	}
	dark := LookupTheme("dark")
	if th.Chrome.Suggest != dark.Chrome.Suggest {
		t.Fatalf("Suggest = %q, want dark %q", th.Chrome.Suggest, dark.Chrome.Suggest)
	}
}

func TestBuiltinYAMLMatchesLoaded(t *testing.T) {
	ClearThemesForTest()
	dir := themesDir(t)
	_, errs := LoadThemesDir(dir)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, name := range []string{"dark", "light"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := ParseThemeYAML(data, name)
			if err != nil {
				t.Fatal(err)
			}
			got := LookupTheme(name)
			if parsed.Name != got.Name || parsed.CodeBG != got.CodeBG || parsed.ChromaName != got.ChromaName {
				t.Fatalf("meta mismatch parsed=%+v got=%+v", parsed, got)
			}
			if parsed.Chrome != got.Chrome {
				t.Fatalf("Chrome mismatch\nparsed: %+v\nloaded: %+v", parsed.Chrome, got.Chrome)
			}
		})
	}
}
