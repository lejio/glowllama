package render

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseThemeYAML(t *testing.T) {
	const src = `
name: sepia-parse
base: dark
code_bg: "#2b241c"
chroma_name: glowllama-sepia-parse
chrome:
  title: "180"
  input_bg: "235"
  suggest: "180"
`
	th, err := ParseThemeYAML([]byte(src), "")
	if err != nil {
		t.Fatal(err)
	}
	if th.Name != "sepia-parse" {
		t.Fatalf("Name = %q", th.Name)
	}
	if th.CodeBG != "#2b241c" {
		t.Fatalf("CodeBG = %q", th.CodeBG)
	}
	if th.ChromaName != "glowllama-sepia-parse" {
		t.Fatalf("ChromaName = %q", th.ChromaName)
	}
	if th.Chrome.Title != "180" || th.Chrome.InputBG != "235" {
		t.Fatalf("Chrome = %+v", th.Chrome)
	}
}

func TestParseThemeYAMLNameFromHint(t *testing.T) {
	const src = `
base: light
chrome:
  title: "125"
`
	th, err := ParseThemeYAML([]byte(src), "from-file")
	if err != nil {
		t.Fatal(err)
	}
	if th.Name != "from-file" {
		t.Fatalf("Name = %q", th.Name)
	}
	if th.CodeBG != codeBGLight {
		t.Fatalf("CodeBG = %q, want light default", th.CodeBG)
	}
	if th.ChromaName != "glowllama-from-file" {
		t.Fatalf("ChromaName = %q", th.ChromaName)
	}
}

func TestParseThemeYAMLBadBase(t *testing.T) {
	_, err := ParseThemeYAML([]byte("name: x\nbase: neon\n"), "")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadThemeFileAndDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pack.yaml")
	body := []byte(`
name: yaml-pack-test
base: dark
code_bg: "#101010"
chrome:
  title: "99"
`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := LoadThemeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := LookupTheme("yaml-pack-test")
	if got.Chrome.Title != "99" || got.CodeBG != "#101010" {
		t.Fatalf("LookupTheme = %+v (parsed %+v)", got.Chrome, th.Chrome)
	}

	loaded, errs := LoadThemesDir(dir)
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if len(loaded) != 1 || loaded[0] != "yaml-pack-test" {
		t.Fatalf("loaded = %v", loaded)
	}

	loaded, errs = LoadThemesDir(filepath.Join(dir, "missing"))
	if len(loaded) != 0 || len(errs) != 0 {
		t.Fatalf("missing dir: loaded=%v errs=%v", loaded, errs)
	}
}
