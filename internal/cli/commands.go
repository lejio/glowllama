package cli

import (
	"context"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/render"
)

// cmdList prints local model tags (NAME, SIZE, MODIFIED) via the provider catalog.
func cmdList(cfg Config) error {
	client, err := newClient(cfg)
	if err != nil {
		return err
	}
	cat, ok := chat.AsCatalog(client)
	if !ok {
		return fmt.Errorf("provider %q does not support listing models", client.ID())
	}
	tags, err := cat.List(context.Background())
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(cfg.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tSIZE\tMODIFIED")
	for _, t := range tags {
		name := t.Name
		if name == "" {
			name = t.Model
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", name, formatBytes(t.Size), t.ModifiedAt)
	}
	return tw.Flush()
}

// cmdPs lists loaded models. PROCESSOR is a coarse SizeVRAM/Size heuristic
// (not a live utilization sample): all VRAM → 100% GPU, mixed → CPU/GPU split.
func cmdPs(cfg Config) error {
	client, err := newClient(cfg)
	if err != nil {
		return err
	}
	run, ok := chat.AsRunning(client)
	if !ok {
		return fmt.Errorf("provider %q does not support ps", client.ID())
	}
	models, err := run.ListRunning(context.Background())
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(cfg.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tSIZE\tPROCESSOR\tUNTIL")
	for _, m := range models {
		name := m.Name
		if name == "" {
			name = m.Model
		}
		proc := "100% CPU"
		if m.SizeVRAM > 0 && m.Size > 0 {
			pct := int(float64(m.SizeVRAM) / float64(m.Size) * 100)
			if pct >= 100 {
				proc = "100% GPU"
			} else if pct > 0 {
				proc = fmt.Sprintf("%d%%/%d%% CPU/GPU", 100-pct, pct)
			}
		}
		until := m.ExpiresAt
		if until == "" {
			until = "-"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", name, formatBytes(m.Size), proc, until)
	}
	return tw.Flush()
}

// cmdShow prints model metadata. The default topic "info" is plain text;
// other topics are wrapped in a fence and Glamour-rendered for readability.
func cmdShow(cfg Config, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: glowllama show <model> [info|license|modelfile|parameters|system|template]")
	}
	model := args[0]
	topic := "info"
	if len(args) >= 2 {
		topic = strings.ToLower(args[1])
	}

	client, err := newClient(cfg)
	if err != nil {
		return err
	}
	insp, ok := chat.AsInspector(client)
	if !ok {
		return fmt.Errorf("provider %q does not support show", client.ID())
	}
	info, err := insp.Show(context.Background(), model)
	if err != nil {
		return err
	}

	var text string
	switch topic {
	case "info":
		var b strings.Builder
		if info.Details != nil {
			for _, k := range []string{"family", "parameter_size", "quantization_level", "format"} {
				if v, ok := info.Details[k]; ok {
					_, _ = fmt.Fprintf(&b, "%s:\t%v\n", k, v)
				}
			}
		}
		if b.Len() == 0 {
			text = "No model details available."
		} else {
			text = b.String()
		}
		_, _ = fmt.Fprint(cfg.Stdout, text)
		return nil
	case "license":
		text = orEmpty(info.License, "No license was specified.")
	case "modelfile":
		text = orEmpty(info.Modelfile, "No Modelfile was returned.")
	case "parameters":
		text = orEmpty(info.Parameters, "No parameters were specified.")
	case "system":
		text = orEmpty(info.System, "No system message was specified.")
	case "template":
		text = orEmpty(info.Template, "No template was specified.")
	default:
		return fmt.Errorf("unknown topic %q; use info|license|modelfile|parameters|system|template", topic)
	}

	width := resolveWidth(cfg)
	r, err := render.New(render.Options{Style: cfg.Style, Width: width})
	if err != nil {
		return err
	}
	out, err := r.Render("```\n" + text + "\n```")
	if err != nil {
		_, _ = fmt.Fprintln(cfg.Stdout, text)
		return nil
	}
	_, _ = fmt.Fprintln(cfg.Stdout, out)
	return nil
}

func orEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// cmdExtension handles `glowllama extension` (currently only list).
func cmdExtension(cfg Config, args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "list") || strings.EqualFold(args[0], "ls") {
		return cmdExtensionList(cfg)
	}
	return fmt.Errorf("usage: glowllama extension list")
}

// cmdExtensionList prints installed packs discovered under ExtensionsDir.
func cmdExtensionList(cfg Config) error {
	if len(cfg.Packs) == 0 {
		_, _ = fmt.Fprintln(cfg.Stdout, "No extensions installed.")
		_, _ = fmt.Fprintf(cfg.Stdout, "Drop a pack into %s/extensions/<id>/\n", cfgDirHelp())
		return nil
	}
	tw := tabwriter.NewWriter(cfg.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tNAME\tCOMMANDS\tAGENTS\tPROVIDER")
	for _, p := range cfg.Packs {
		m := p.Manifest
		prov := "-"
		if m.Provider != nil && m.Provider.ID != "" {
			prov = m.Provider.ID
		} else if m.Provider != nil {
			prov = m.ID
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%s\n",
			m.ID, m.Name, len(m.Commands), len(m.Agents), prov)
	}
	return tw.Flush()
}
