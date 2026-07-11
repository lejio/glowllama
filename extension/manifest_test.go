package extension_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geneni/glowllama/extension"
)

func TestParseManifestAndLoadDir(t *testing.T) {
	dir := t.TempDir()
	pack := filepath.Join(dir, "hello")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(`
api_version: 1
id: hello
name: Hello
description: test
commands:
  - names: ["/hello"]
    usage: "/hello"
    label: Say hello
    notice: "hello from pack"
agents:
  - id: echo
    label: Echo
    entry: builtin:echo
`)
	if err := os.WriteFile(filepath.Join(pack, "extension.yaml"), body, 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := extension.ParseManifest(body, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "hello" || len(m.Commands) != 1 {
		t.Fatalf("%+v", m)
	}
	acts := m.Commands[0].EffectiveActions()
	if len(acts) != 1 || acts[0].Type != "notice" {
		t.Fatalf("EffectiveActions = %+v", acts)
	}

	packs, errs := extension.LoadDir(dir)
	if len(errs) != 0 {
		t.Fatalf("errs: %v", errs)
	}
	if len(packs) != 1 || packs[0].Manifest.ID != "hello" {
		t.Fatalf("packs=%+v", packs)
	}
}

func TestParseManifestActions(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
		check   func(t *testing.T, m extension.Manifest)
	}{
		{
			name: "actions only",
			body: `
api_version: 1
id: x
commands:
  - names: ["/a"]
    actions:
      - type: notice
        text: hi
      - type: copy
        text: "{{args}}"
      - type: open
        url: https://example.com
`,
			check: func(t *testing.T, m extension.Manifest) {
				t.Helper()
				if len(m.Commands[0].EffectiveActions()) != 3 {
					t.Fatalf("%+v", m.Commands[0].EffectiveActions())
				}
			},
		},
		{
			name: "notice plus actions",
			body: `
api_version: 1
id: x
commands:
  - names: ["/a"]
    notice: first
    actions:
      - type: copy
        text: second
`,
			check: func(t *testing.T, m extension.Manifest) {
				t.Helper()
				acts := m.Commands[0].EffectiveActions()
				if len(acts) != 2 || acts[0].Text != "first" || acts[1].Type != "copy" {
					t.Fatalf("%+v", acts)
				}
			},
		},
		{
			name: "missing notice and actions",
			body: `
api_version: 1
id: x
commands:
  - names: ["/a"]
`,
			wantErr: "needs notice or actions",
		},
		{
			name: "unknown type",
			body: `
api_version: 1
id: x
commands:
  - names: ["/a"]
    actions:
      - type: eval
        text: x
`,
			wantErr: "unknown type",
		},
		{
			name: "open non-http",
			body: `
api_version: 1
id: x
commands:
  - names: ["/a"]
    actions:
      - type: open
        url: file:///etc/passwd
`,
			wantErr: "http(s)",
		},
		{
			name: "copy missing text",
			body: `
api_version: 1
id: x
commands:
  - names: ["/a"]
    actions:
      - type: copy
`,
			wantErr: "needs text",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := extension.ParseManifest([]byte(tc.body), "x")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err=%v want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.check != nil {
				tc.check(t, m)
			}
		})
	}
}

func TestParseManifestRejectsBadCommand(t *testing.T) {
	_, err := extension.ParseManifest([]byte(`
api_version: 1
id: x
commands:
  - names: ["hello"]
    notice: hi
`), "x")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadDirMissing(t *testing.T) {
	packs, errs := extension.LoadDir(filepath.Join(t.TempDir(), "nope"))
	if packs != nil || errs != nil {
		t.Fatalf("packs=%v errs=%v", packs, errs)
	}
}
