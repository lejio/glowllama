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

	"github.com/geneni/glowllama/internal/ollama"
)

const DefaultModel = "qwen3-coder:30b"

// Config holds shared CLI options.
type Config struct {
	Style  string
	Width  int
	Host   string
	Stdout io.Writer
	Stderr io.Writer
}

// Root dispatches glowllama subcommands from argv (typically os.Args[1:]).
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
		return RunTUI(cfg, defaultModel())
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
	default:
		// Backward compatible: glowllama [model]
		if strings.HasPrefix(cmd, "-") {
			return fmt.Errorf("unknown flag %q; try glowllama help", cmd)
		}
		return RunTUI(cfg, cmd)
	}
}

func parseGlobal(args []string) (Config, []string, error) {
	cfg := Config{
		Style: envOr("GLOWLLAMA_STYLE", "dark"),
		Width: envInt("GLOWLLAMA_WIDTH", 0),
		Host:  envOr("OLLAMA_HOST", "http://localhost:11434"),
	}

	fs := flag.NewFlagSet("glowllama", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	style := fs.String("s", cfg.Style, "Glamour style")
	width := fs.Int("w", cfg.Width, "word wrap width (0 = terminal)")
	host := fs.String("host", cfg.Host, "Ollama base URL")
	if err := fs.Parse(args); err != nil {
		return cfg, nil, err
	}
	cfg.Style = *style
	cfg.Width = *width
	cfg.Host = *host
	return cfg, fs.Args(), nil
}

func defaultModel() string {
	return envOr("OLLAMA_MODEL", DefaultModel)
}

func printHelp(w io.Writer) {
	_, _ = fmt.Fprintf(w, `Usage: glowllama [flags] [command]

Live Ollama chat with Glamour markdown rendering.

Commands:
  run [model] [prompt…]   One-shot prompt (Glamour) or interactive TUI
  list, ls                List local models
  show <model> [topic]    Show model metadata
  ps                      List running models
  help                    Show this help

With no command, glowllama [model] starts the interactive TUI.

Flags:
  -s string     Glamour style (default %q)
  -w int        Wrap width (0 = terminal width)
  -host string  Ollama base URL (default %q)

Environment:
  OLLAMA_HOST, OLLAMA_MODEL, GLOWLLAMA_STYLE, GLOWLLAMA_WIDTH
`, envOr("GLOWLLAMA_STYLE", "dark"), envOr("OLLAMA_HOST", "http://localhost:11434"))
}

func newClient(cfg Config) (*ollama.Client, error) {
	client := ollama.NewClient(cfg.Host)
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
