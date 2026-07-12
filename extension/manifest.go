// Package extension loads drop-in packs from a directory of manifests and
// optionally runs hashed sidecar binaries over stdio NDJSON.
//
// Sidecars are an explicit trust boundary: registration and process start
// require allow_sidecars plus a matching sidecar_sha256. The default Ollama
// path stays pure HTTP and never execs pack binaries. See EXTENSION.md.
package extension

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Manifest is extension.yaml (api_version 1).
type Manifest struct {
	APIVersion  int           `yaml:"api_version"`
	ID          string        `yaml:"id"`
	Name        string        `yaml:"name"`
	Description string        `yaml:"description"`
	Commands    []CommandSpec `yaml:"commands"`
	Agents      []AgentSpec   `yaml:"agents"`
	Provider    *ProviderSpec `yaml:"provider"`
}

// ActionSpec is one host-executed recipe step (no pack code runs in-process).
// Types: notice (status text), copy (clipboard), open (http/https URL only).
type ActionSpec struct {
	Type string `yaml:"type"` // notice | copy | open
	Text string `yaml:"text"` // notice, copy
	URL  string `yaml:"url"`  // open (http/https only)
}

// CommandSpec is a declarative slash command (hosted in-process).
type CommandSpec struct {
	Names   []string     `yaml:"names"`
	Usage   string       `yaml:"usage"`
	Label   string       `yaml:"label"`
	Notice  string       `yaml:"notice"`  // shorthand for a notice action
	Actions []ActionSpec `yaml:"actions"` // recipe steps; may combine with notice
}

// AgentSpec declares an agent recipe (runner resolved by entry).
type AgentSpec struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
	Entry string `yaml:"entry"` // builtin:echo | sidecar:<toolname>
}

// ProviderSpec optionally bridges a sidecar as a chat provider.
type ProviderSpec struct {
	ID            string `yaml:"id"`
	Sidecar       string `yaml:"sidecar"`        // path relative to pack dir
	SidecarSHA256 string `yaml:"sidecar_sha256"` // required to register/run when allow_sidecars
}

// Pack is a loaded extension directory.
type Pack struct {
	Dir      string
	Manifest Manifest
}

// ParseManifest decodes extension.yaml bytes.
func ParseManifest(data []byte, idHint string) (Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse extension.yaml: %w", err)
	}
	if m.APIVersion == 0 {
		m.APIVersion = 1
	}
	if m.APIVersion != 1 {
		return Manifest{}, fmt.Errorf("unsupported api_version %d (want 1)", m.APIVersion)
	}
	if strings.TrimSpace(m.ID) == "" {
		m.ID = strings.TrimSpace(idHint)
	}
	if m.ID == "" {
		return Manifest{}, fmt.Errorf("extension id is required")
	}
	if m.Name == "" {
		m.Name = m.ID
	}
	for i, c := range m.Commands {
		if len(c.Names) == 0 {
			return Manifest{}, fmt.Errorf("extension %q: command %d has no names", m.ID, i)
		}
		for j, n := range c.Names {
			n = strings.ToLower(strings.TrimSpace(n))
			if !strings.HasPrefix(n, "/") {
				return Manifest{}, fmt.Errorf("extension %q: command name %q must start with /", m.ID, c.Names[j])
			}
			m.Commands[i].Names[j] = n
		}
		if c.Notice == "" && len(c.Actions) == 0 {
			return Manifest{}, fmt.Errorf("extension %q: command %v needs notice or actions", m.ID, c.Names)
		}
		for j, a := range c.Actions {
			if err := validateAction(m.ID, c.Names, j, a); err != nil {
				return Manifest{}, err
			}
			m.Commands[i].Actions[j].Type = strings.ToLower(strings.TrimSpace(a.Type))
		}
	}
	return m, nil
}

func validateAction(extID string, names []string, idx int, a ActionSpec) error {
	t := strings.ToLower(strings.TrimSpace(a.Type))
	switch t {
	case "notice", "copy":
		if strings.TrimSpace(a.Text) == "" {
			return fmt.Errorf("extension %q: command %v action %d (%s) needs text", extID, names, idx, t)
		}
	case "open":
		// Restrict to http(s) so packs cannot open file:// or custom schemes.
		u := strings.TrimSpace(a.URL)
		if u == "" {
			return fmt.Errorf("extension %q: command %v action %d (open) needs url", extID, names, idx)
		}
		parsed, err := url.Parse(u)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("extension %q: command %v action %d (open) url must be http(s)", extID, names, idx)
		}
	default:
		return fmt.Errorf("extension %q: command %v action %d: unknown type %q (want notice, copy, open)", extID, names, idx, a.Type)
	}
	return nil
}

// EffectiveActions returns the host recipe for a command: optional notice
// shorthand first, then explicit actions.
func (c CommandSpec) EffectiveActions() []ActionSpec {
	var out []ActionSpec
	if strings.TrimSpace(c.Notice) != "" {
		out = append(out, ActionSpec{Type: "notice", Text: c.Notice})
	}
	out = append(out, c.Actions...)
	return out
}

// LoadDir loads every subdirectory that contains extension.yaml.
// Invalid packs are skipped; errors are returned for warnings.
func LoadDir(dir string) (packs []Pack, errs []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []error{err}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		packDir := filepath.Join(dir, e.Name())
		path := filepath.Join(packDir, "extension.yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		m, err := ParseManifest(data, e.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		packs = append(packs, Pack{Dir: packDir, Manifest: m})
	}
	return packs, errs
}

// SidecarPath resolves the provider sidecar binary path for a pack.
func (p Pack) SidecarPath() string {
	if p.Manifest.Provider == nil || p.Manifest.Provider.Sidecar == "" {
		return ""
	}
	s := p.Manifest.Provider.Sidecar
	if filepath.IsAbs(s) {
		return s
	}
	return filepath.Join(p.Dir, s)
}
