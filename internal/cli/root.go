// Package cli is the glowllama command entry: global flags, config/theme/
// extension loading, provider selection, and subcommands (run, list, show, ps,
// extension). Interactive chat lives in internal/ui; this package only wires it.
//
// Precedence for style/width/provider/host: config.yaml < env < flags.
// Model: config.yaml < OLLAMA_MODEL < DefaultModel (argv model still wins for TUI).
// session: / ui: come from config.yaml only (session seeded; /set overrides live).
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/geneni/glowllama/agent"
	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/extension"
	"github.com/geneni/glowllama/internal/config"
	"github.com/geneni/glowllama/internal/provider"
	"github.com/geneni/glowllama/internal/ui"
)

// DefaultModel is used when neither config, argv, nor OLLAMA_MODEL picks a model.
const DefaultModel = "qwen3-coder:30b"

const defaultHost = "http://localhost:11434"

// Config holds shared CLI options for subcommands and the TUI.
type Config struct {
	Style         string
	Width         int
	Host          string
	Model         string // resolved default model (config → env → DefaultModel)
	Provider      string
	AllowSidecars bool
	Session       config.ResolvedSession
	UI            config.ResolvedUI
	Stdout        io.Writer
	Stderr        io.Writer
	ExtraCommands []ui.Command
	Packs         []extension.Pack
}

// Root dispatches glowllama subcommands from argv (typically os.Args[1:]).
// Bare `glowllama` or `glowllama <model>` starts the TUI.
func Root(args []string) error {
	cfg, rest, err := parseGlobal(args)
	if err != nil {
		return err
	}
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}

	if len(rest) == 0 {
		return RunTUI(cfg, cfg.Model)
	}

	cmd := rest[0]
	switch strings.ToLower(cmd) {
	case "help", "-h", "--help":
		printHelp(cfg.Stderr)
		return nil
	case "run":
		return cmdRun(cfg, rest[1:])
	case "list", "ls":
		return cmdList(cfg)
	case "show":
		return cmdShow(cfg, rest[1:])
	case "ps":
		return cmdPs(cfg)
	case "extension", "ext":
		return cmdExtension(cfg, rest[1:])
	default:
		if strings.HasPrefix(cmd, "-") {
			return fmt.Errorf("unknown flag %q; try glowllama help", cmd)
		}
		return RunTUI(cfg, cmd)
	}
}

func parseGlobal(args []string) (Config, []string, error) {
	cfg := Config{
		Width:    0,
		Host:     defaultHost,
		Model:    DefaultModel,
		Provider: "ollama",
		Session:  config.File{}.ResolveSession(),
		UI:       config.File{}.ResolveUI(),
	}

	// 1) Seed config dir (config.yaml + themes + extensions/) if missing.
	if err := config.EnsureDefaults(); err != nil {
		fmt.Fprintf(os.Stderr, "glowllama: config seed: %v\n", err)
	}

	// 2) Load theme packs.
	if _, errs := config.LoadUserThemes(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "glowllama: theme: %v\n", e)
		}
	}

	// 3) Load extension pack metadata (commands/agents applied after config).
	packs, errs := config.LoadUserExtensions()
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "glowllama: extension: %v\n", e)
		}
	}
	cfg.Packs = packs

	// 4) config.yaml defaults (before env/flags).
	if file, err := config.Load(); err != nil {
		fmt.Fprintf(os.Stderr, "glowllama: config: %v\n", err)
	} else {
		if file.Style != "" {
			cfg.Style = file.Style
		}
		if file.Width != 0 {
			cfg.Width = file.Width
		}
		if file.Provider != "" {
			cfg.Provider = file.Provider
		}
		if file.Host != "" {
			cfg.Host = file.Host
		}
		if file.Model != "" {
			cfg.Model = file.Model
		}
		cfg.AllowSidecars = file.AllowSidecars
		cfg.Session = file.ResolveSession()
		cfg.UI = file.ResolveUI()
	}
	if cfg.Style == "" {
		cfg.Style = "dark"
	}
	if cfg.Provider == "" {
		cfg.Provider = "ollama"
	}

	// 5) Environment overrides config
	if v := os.Getenv("GLOWLLAMA_STYLE"); v != "" {
		cfg.Style = v
	}
	if v := os.Getenv("GLOWLLAMA_WIDTH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Width = n
		}
	}
	if v := os.Getenv("GLOWLLAMA_PROVIDER"); v != "" {
		cfg.Provider = v
	}
	if v := os.Getenv("OLLAMA_HOST"); v != "" {
		cfg.Host = v
	}
	if v := os.Getenv("OLLAMA_MODEL"); v != "" {
		cfg.Model = v
	}
	if v := os.Getenv("GLOWLLAMA_ALLOW_SIDECARS"); v != "" {
		if b, ok := parseBoolEnv(v); ok {
			cfg.AllowSidecars = b
		}
	}

	// Apply packs once allow_sidecars is known.
	applyExtensionPacks(packs, cfg.AllowSidecars)
	cfg.ExtraCommands = ui.CommandsFromPacks(packs)

	// 6) Flags override env
	fs := flag.NewFlagSet("glowllama", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	style := fs.String("s", cfg.Style, "theme / Glamour style")
	width := fs.Int("w", cfg.Width, "word wrap width (0 = terminal)")
	host := fs.String("host", cfg.Host, "provider base URL")
	prov := fs.String("provider", cfg.Provider, "chat provider id")
	if err := fs.Parse(args); err != nil {
		return cfg, nil, err
	}
	cfg.Style = *style
	cfg.Width = *width
	cfg.Host = *host
	cfg.Provider = *prov
	return cfg, fs.Args(), nil
}

// applyExtensionPacks registers agents always, and sidecar providers/tool
// runners only when allow_sidecars is true and sidecar_sha256 verifies.
// Failures are warned on stderr and skipped so a bad pack never blocks startup.
func applyExtensionPacks(packs []extension.Pack, allowSidecars bool) {
	ui.RegisterAgentsFromPacks(packs)
	for _, p := range packs {
		if p.Manifest.Provider == nil {
			continue
		}
		path := p.SidecarPath()
		if path == "" {
			continue
		}
		id := p.Manifest.Provider.ID
		if id == "" {
			id = p.Manifest.ID
		}
		if !allowSidecars {
			fmt.Fprintf(os.Stderr, "glowllama: extension %q: sidecar skipped (set allow_sidecars: true in config.yaml)\n", p.Manifest.ID)
			continue
		}
		sum := strings.TrimSpace(p.Manifest.Provider.SidecarSHA256)
		if sum == "" {
			fmt.Fprintf(os.Stderr, "glowllama: extension %q: sidecar skipped (missing sidecar_sha256)\n", p.Manifest.ID)
			continue
		}
		if err := extension.VerifyFileSHA256(path, sum); err != nil {
			fmt.Fprintf(os.Stderr, "glowllama: extension %q: sidecar skipped (%v)\n", p.Manifest.ID, err)
			continue
		}
		sid, spath, sha := id, path, sum
		provider.Register(sid, func(string) (chat.Provider, error) {
			return extension.NewSidecarProvider(sid, spath, sha), nil
		})
		agent.RegisterToolRunner(p.Manifest.ID, extension.SidecarToolRunner{
			Proc: extension.NewSidecarProcess(spath, sha),
		})
	}
}

func parseBoolEnv(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

func defaultModel(cfg Config) string {
	if cfg.Model != "" {
		return cfg.Model
	}
	return DefaultModel
}

func printHelp(w io.Writer) {
	_, _ = fmt.Fprintf(w, `Usage: glowllama [flags] [command]

Live Ollama chat with Glamour markdown rendering.

Commands:
  run [model] [prompt…]   One-shot prompt (Glamour) or interactive TUI
  list, ls                List local models
  show <model> [topic]    Show model metadata
  ps                      List running models
  extension list          List installed extension packs
  help                    Show this help

With no command, glowllama [model] starts the interactive TUI.

Flags:
  -s string         Theme name (default %q)
  -w int            Wrap width (0 = terminal width)
  -host string      Provider base URL (default %q)
  -provider string  Provider id (default %q)

Environment:
  OLLAMA_HOST, OLLAMA_MODEL, GLOWLLAMA_STYLE, GLOWLLAMA_WIDTH
  GLOWLLAMA_PROVIDER, GLOWLLAMA_ALLOW_SIDECARS, GLOWLLAMA_CONFIG_DIR

Config:
  %s/config.yaml          defaults (see CONFIG.md)
  %s/themes/*.yaml        theme packs
  %s/extensions/*/        drop-in extension packs
`, envOr("GLOWLLAMA_STYLE", "dark"), envOr("OLLAMA_HOST", defaultHost), envOr("GLOWLLAMA_PROVIDER", "ollama"),
		cfgDirHelp(), cfgDirHelp(), cfgDirHelp())
}

func cfgDirHelp() string {
	dir, err := config.Dir()
	if err != nil {
		return "$CONFIG/glowllama"
	}
	return dir
}

func newClient(cfg Config) (chat.Provider, error) {
	client, err := provider.Lookup(cfg.Provider, cfg.Host)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(context.Background()); err != nil {
		return nil, err
	}
	return client, nil
}

func resolveWidth(cfg Config) int {
	if cfg.Width > 0 {
		return cfg.Width
	}
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 20 {
		return w
	}
	return 80
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func formatBytes(n int64) string {
	const (
		kb = 1000
		mb = 1000 * kb
		gb = 1000 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
