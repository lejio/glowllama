package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// themeFile is the shareable YAML theme pack schema (see THEME.md).
type themeFile struct {
	Name       string     `yaml:"name"`
	Base       string     `yaml:"base"` // dark|light → Glamour StyleConfig only
	CodeBG     string     `yaml:"code_bg"`
	ChromaName string     `yaml:"chroma_name"`
	Chrome     chromeFile `yaml:"chrome"`
}

// chromeFile maps snake_case YAML keys to Chrome fields.
type chromeFile struct {
	Title            string `yaml:"title"`
	Status           string `yaml:"status"`
	User             string `yaml:"user"`
	Assistant        string `yaml:"assistant"`
	Error            string `yaml:"error"`
	Help             string `yaml:"help"`
	Rule             string `yaml:"rule"`
	Suggest          string `yaml:"suggest"`
	SuggestActive    string `yaml:"suggest_active"`
	Spinner          string `yaml:"spinner"`
	Meter            string `yaml:"meter"`
	MeterWarn        string `yaml:"meter_warn"`
	InputBG          string `yaml:"input_bg"`
	InputPrompt      string `yaml:"input_prompt"`
	InputPlaceholder string `yaml:"input_placeholder"`
	InputText        string `yaml:"input_text"`
	InputBlurPrompt  string `yaml:"input_blur_prompt"`
	InputBlurText    string `yaml:"input_blur_text"`
}

func (c chromeFile) toChrome() Chrome {
	return Chrome{
		Title:            c.Title,
		Status:           c.Status,
		User:             c.User,
		Assistant:        c.Assistant,
		Error:            c.Error,
		Help:             c.Help,
		Rule:             c.Rule,
		Suggest:          c.Suggest,
		SuggestActive:    c.SuggestActive,
		Spinner:          c.Spinner,
		Meter:            c.Meter,
		MeterWarn:        c.MeterWarn,
		InputBG:          c.InputBG,
		InputPrompt:      c.InputPrompt,
		InputPlaceholder: c.InputPlaceholder,
		InputText:        c.InputText,
		InputBlurPrompt:  c.InputBlurPrompt,
		InputBlurText:    c.InputBlurText,
	}
}

// ParseThemeYAML decodes a theme pack from YAML bytes.
// nameHint is used when the YAML omits name (typically the filename stem).
// base: dark|light selects Glamour StyleConfig (not chrome) via glamourBase.
func ParseThemeYAML(data []byte, nameHint string) (Theme, error) {
	var f themeFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return Theme{}, fmt.Errorf("parse theme yaml: %w", err)
	}
	name := strings.TrimSpace(f.Name)
	if name == "" {
		name = strings.TrimSpace(nameHint)
	}
	if name == "" {
		return Theme{}, fmt.Errorf("theme name is required")
	}
	base := strings.ToLower(strings.TrimSpace(f.Base))
	if base == "" {
		base = "dark"
	}
	if base != "dark" && base != "light" {
		return Theme{}, fmt.Errorf("theme %q: base must be dark or light, got %q", name, f.Base)
	}

	styleCfg, defaultCodeBG := glamourBase(base)
	codeBG := strings.TrimSpace(f.CodeBG)
	if codeBG == "" {
		codeBG = defaultCodeBG
	}
	chroma := strings.TrimSpace(f.ChromaName)
	if chroma == "" {
		chroma = "glowllama-" + name
	}

	applyCodeBackground(&styleCfg, codeBG)

	return Theme{
		Name:        name,
		StyleConfig: styleCfg,
		CodeBG:      codeBG,
		ChromaName:  chroma,
		Chrome:      f.Chrome.toChrome(),
	}, nil
}

// LoadThemeFile reads a YAML theme pack and registers it.
func LoadThemeFile(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	t, err := ParseThemeYAML(data, stem)
	if err != nil {
		return Theme{}, err
	}
	RegisterTheme(t)
	return LookupTheme(t.Name), nil
}

// LoadThemesDir registers every *.yaml / *.yml theme in dir.
// Registers "dark" first when present so other packs can merge empty chrome fields.
// Missing dir is a no-op. Invalid files are skipped; errors are returned for warnings.
func LoadThemesDir(dir string) (loaded []string, errs []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []error{err}
	}

	var dark Theme
	var haveDark bool
	var others []Theme

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		t, err := ParseThemeYAML(data, stem)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if t.Name == "dark" {
			dark = t
			haveDark = true
		} else {
			others = append(others, t)
		}
	}

	if haveDark {
		themeMu.Lock()
		registerThemeRawLocked(dark)
		themeMu.Unlock()
		loaded = append(loaded, "dark")
	}
	for _, t := range others {
		RegisterTheme(t)
		loaded = append(loaded, t.Name)
	}
	return loaded, errs
}
