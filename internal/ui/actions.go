package ui

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"

	"github.com/atotto/clipboard"
	"github.com/geneni/glowllama/extension"
)

// runActions executes a declarative extension recipe (notice / copy / open).
// Unknown types are skipped with an error (ParseManifest already rejects them;
// this is a safety net). open only allows http(s) URLs via the OS opener.
func runActions(ctx CommandCtx, actions []extension.ActionSpec, args []string) {
	argText := strings.Join(args, " ")
	for _, a := range actions {
		switch strings.ToLower(strings.TrimSpace(a.Type)) {
		case "notice":
			ctx.AppendNotice(substArgs(a.Text, argText))
		case "copy":
			text := substArgs(a.Text, argText)
			if err := clipboard.WriteAll(text); err != nil {
				ctx.SetError("clipboard: " + err.Error())
				return
			}
			ctx.AppendNotice("copied to clipboard")
		case "open":
			u := strings.TrimSpace(a.URL)
			if err := openHTTPURL(u); err != nil {
				ctx.SetError(err.Error())
				return
			}
			ctx.AppendNotice("opened " + u)
		default:
			ctx.SetError(fmt.Sprintf("unknown action type %q", a.Type))
			return
		}
	}
}

func substArgs(text, args string) string {
	return strings.ReplaceAll(text, "{{args}}", args)
}

// openHTTPURL launches the system opener for an http(s) URL only.
// Process.Release avoids waiting on the helper so the TUI stays responsive.
func openHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("open: url must be http(s)")
	}
	safe := u.String()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", safe)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", safe)
	default:
		cmd = exec.Command("xdg-open", safe)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}
