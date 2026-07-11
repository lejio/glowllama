// Package config resolves the user config directory, seeds defaults, and loads
// config.yaml plus theme and extension packs.
//
// Override the root with GLOWLLAMA_CONFIG_DIR (tests and custom layouts).
// EnsureDefaults never overwrites existing files.
package config

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/geneni/glowllama/extension"
	"github.com/geneni/glowllama/render"
)

const appDirName = "glowllama"

// Bundled dark/light packs seeded into ThemesDir when missing.
//
//go:embed bundled/dark.yaml bundled/light.yaml
var bundledThemes embed.FS

const defaultConfigYAML = "style: dark\nprovider: ollama\n"

// File is the optional config.yaml schema.
type File struct {
	Style         string `yaml:"style"`
	Width         int    `yaml:"width"`
	Provider      string `yaml:"provider"`
	AllowSidecars bool   `yaml:"allow_sidecars"` // required to exec extension sidecars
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
