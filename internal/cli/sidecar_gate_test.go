package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/geneni/glowllama/agent"
	"github.com/geneni/glowllama/extension"
	"github.com/geneni/glowllama/internal/provider"
)

func TestApplyExtensionPacksSidecarGating(t *testing.T) {
	agent.ClearForTest()
	dir := t.TempDir()
	bin := filepath.Join(dir, "sidecar.sh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sum, err := extension.FileSHA256Hex(bin)
	if err != nil {
		t.Fatal(err)
	}

	pack := extension.Pack{
		Dir: dir,
		Manifest: extension.Manifest{
			ID: "gated",
			Provider: &extension.ProviderSpec{
				ID:            "gated-cloud",
				Sidecar:       "sidecar.sh",
				SidecarSHA256: sum,
			},
		},
	}

	// allow=false → not registered
	applyExtensionPacks([]extension.Pack{pack}, false)
	if _, err := provider.Lookup("gated-cloud", ""); err == nil {
		t.Fatal("expected unknown provider when sidecars disallowed")
	}
	if _, ok := agent.LookupToolRunner("gated"); ok {
		t.Fatal("expected no tool runner when sidecars disallowed")
	}

	// missing hash → not registered
	packNoHash := pack
	p2 := *pack.Manifest.Provider
	p2.SidecarSHA256 = ""
	packNoHash.Manifest.Provider = &p2
	applyExtensionPacks([]extension.Pack{packNoHash}, true)
	if _, err := provider.Lookup("gated-cloud", ""); err == nil {
		t.Fatal("expected unknown provider when hash missing")
	}
	if _, ok := agent.LookupToolRunner("gated"); ok {
		t.Fatal("expected no tool runner when hash missing")
	}

	// allow + good hash → registered
	applyExtensionPacks([]extension.Pack{pack}, true)
	got, err := provider.Lookup("gated-cloud", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID() != "gated-cloud" {
		t.Fatalf("id = %q", got.ID())
	}
	if _, ok := agent.LookupToolRunner("gated"); !ok {
		t.Fatal("expected tool runner when sidecars allowed")
	}
}

func TestParseBoolEnv(t *testing.T) {
	cases := []struct {
		in     string
		want   bool
		wantOK bool
	}{
		{"true", true, true},
		{"1", true, true},
		{"yes", true, true},
		{"false", false, true},
		{"0", false, true},
		{"nope", false, false},
	}
	for _, tc := range cases {
		got, ok := parseBoolEnv(tc.in)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Fatalf("%q: got (%v,%v) want (%v,%v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestParseGlobalAllowSidecarsEnv(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GLOWLLAMA_CONFIG_DIR", tmp)
	t.Setenv("GLOWLLAMA_ALLOW_SIDECARS", "true")
	t.Setenv("GLOWLLAMA_STYLE", "")
	t.Setenv("GLOWLLAMA_WIDTH", "")
	t.Setenv("GLOWLLAMA_PROVIDER", "")

	cfg, _, err := parseGlobal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AllowSidecars {
		t.Fatal("expected AllowSidecars from env")
	}
}
