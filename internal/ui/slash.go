package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/ollama"
)

const (
	usageShow      = "Available Commands:\n  /show info\n  /show license\n  /show modelfile\n  /show parameters\n  /show system\n  /show template"
	usageSet       = "Available Commands:\n  /set parameter ...\n  /set system <string>\n  /set history\n  /set nohistory\n  /set wordwrap\n  /set nowordwrap\n  /set format json\n  /set noformat\n  /set verbose\n  /set quiet\n  /set think [level]\n  /set nothink"
	usageParameter = "Available Commands:\n  /set parameter <name> <value>"
)

// handleSlash runs a leading slash command. Returns handled=true for any input
// that starts with "/" — including unknown commands — so the line is never
// forwarded to the model as a user prompt. quit=true means exit the TUI.
func (m *Model) handleSlash(prompt string) (handled bool, quit bool) {
	fields := strings.Fields(prompt)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return false, false
	}
	cmd := strings.ToLower(fields[0])
	args := fields[1:]
	m.textarea.Reset()
	m.showErr = ""
	m.clearNotice()

	if m.registry == nil {
		m.registry = newCommandRegistry(nil)
	}
	c, ok := m.registry.lookup(cmd)
	if !ok {
		// Unknown /foo still counts as handled: notice only, no chat turn.
		m.appendNotice(fmt.Sprintf("Unknown command '%s'. Type /help for help", cmd))
		return true, false
	}
	res := c.Run(CommandCtx{m: m}, args)
	return true, res.Quit
}

// clearSession drops chat history and the rendered transcript but keeps the
// session system message (re-seeded into history when set).
func (m *Model) clearSession() {
	m.history = nil
	m.transcript = ""
	m.ctxUsed = 0
	if m.session.System != "" {
		m.history = []ollama.Message{{Role: "system", Content: m.session.System}}
	}
	m.appendNotice("Cleared session context")
}

// cmdShow fetches /api/show for the current model and prints a topic
// (info, license, modelfile, parameters, system, template).
func (m *Model) cmdShow(args []string) {
	if len(args) == 0 {
		m.appendNotice(usageShow)
		return
	}
	kind := strings.ToLower(args[0])
	insp, ok := chat.AsInspector(m.client)
	if !ok {
		m.showErr = "provider does not support show"
		m.setNotice("show failed")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	info, err := insp.Show(ctx, m.cfg.Model)
	if err != nil {
		m.showErr = err.Error()
		m.setNotice("show failed")
		return
	}
	var text string
	switch kind {
	case "info":
		text = formatShowInfo(info)
	case "license":
		text = orEmpty(info.License, "No license was specified in this model's modelfile.")
	case "modelfile":
		text = orEmpty(info.Modelfile, "No Modelfile was returned.")
	case "parameters":
		text = orEmpty(info.Parameters, "No parameters were specified in this model's modelfile.")
	case "system":
		if m.session.System != "" {
			text = m.session.System
		} else {
			text = orEmpty(info.System, "No system message was specified in this model's modelfile.")
		}
	case "template":
		text = orEmpty(info.Template, "No template was specified in this model's modelfile.")
	default:
		m.appendNotice(usageShow)
		return
	}
	m.appendShowOutput(text)
	m.setNotice(fmt.Sprintf("show %s", kind))
}

func formatShowInfo(info *ollama.ShowResponse) string {
	var b strings.Builder
	if len(info.Details) > 0 {
		if v, ok := info.Details["family"]; ok {
			fmt.Fprintf(&b, "Family:              %v\n", v)
		}
		if v, ok := info.Details["parameter_size"]; ok {
			fmt.Fprintf(&b, "Parameter Size:      %v\n", v)
		}
		if v, ok := info.Details["quantization_level"]; ok {
			fmt.Fprintf(&b, "Quantization Level:  %v\n", v)
		}
		if v, ok := info.Details["format"]; ok {
			fmt.Fprintf(&b, "Format:              %v\n", v)
		}
	}
	if b.Len() == 0 && len(info.ModelInfo) > 0 {
		raw, _ := json.MarshalIndent(info.ModelInfo, "", "  ")
		return string(raw)
	}
	if b.Len() == 0 {
		return "No model details available."
	}
	return strings.TrimRight(b.String(), "\n")
}

// cmdLoad switches the active model after verifying it via Show, then clears
// the chat (system message is preserved when set).
func (m *Model) cmdLoad(args []string) {
	if len(args) != 1 {
		m.appendNotice("usage: /load <model>")
		return
	}
	name := args[0]
	insp, ok := chat.AsInspector(m.client)
	if !ok {
		m.showErr = "provider does not support load/show"
		m.setNotice("load failed")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	info, err := insp.Show(ctx, name)
	if err != nil {
		m.showErr = err.Error()
		m.setNotice("load failed")
		return
	}
	m.cfg.Model = name
	m.history = nil
	m.transcript = ""
	m.ctxUsed = 0
	if m.session.System != "" {
		m.history = []ollama.Message{{Role: "system", Content: m.session.System}}
	}
	m.refreshContextMax(info)
	m.refreshLocalModels()
	m.refreshModelLoaded()
	m.appendNotice(fmt.Sprintf("Loaded %s", name))
	m.status = m.readyStatus()
}

// cmdSave creates a derived Ollama model from this session via /api/create.
// System-role history rows are omitted from the MESSAGE payload because the
// system string is passed separately (CreateModel's SYSTEM field).
func (m *Model) cmdSave(args []string) {
	if len(args) != 1 {
		m.appendNotice("usage: /save <name>")
		return
	}
	name := args[0]
	msgs := make([]ollama.Message, 0, len(m.history))
	for _, msg := range m.history {
		if msg.Role == "system" {
			continue
		}
		msgs = append(msgs, msg)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	fac, ok := chat.AsFactory(m.client)
	if !ok {
		m.showErr = "provider does not support save"
		m.setNotice("save failed")
		return
	}
	if err := fac.CreateModel(ctx, name, m.cfg.Model, m.session.System, msgs); err != nil {
		m.showErr = err.Error()
		m.setNotice("save failed")
		return
	}
	m.appendNotice(fmt.Sprintf("Created '%s'", name))
	m.setNotice(fmt.Sprintf("saved %s", name))
}

// cmdSet applies session options (/set parameter, system, history, format,
// think, …). Think accepts either a level string (/set think high) or a bare
// boolean toggle (/set think); /set nothink clears the level and sets false.
func (m *Model) cmdSet(args []string) {
	if len(args) == 0 {
		m.appendNotice(usageSet)
		return
	}
	switch strings.ToLower(args[0]) {
	case "parameter":
		if len(args) < 3 {
			m.appendNotice(usageParameter)
			return
		}
		name := args[1]
		val := ollama.ParseOptionValue(strings.Join(args[2:], " "))
		if m.session.Options == nil {
			m.session.Options = map[string]any{}
		}
		m.session.Options[name] = val
		if name == "num_ctx" {
			if n := numCtxFromOptions(m.session.Options); n > 0 {
				m.ctxMax = n
			}
		}
		m.appendNotice(fmt.Sprintf("Set parameter '%s' to '%v'", name, val))
		m.setNotice("parameter set")

	case "system":
		rest := strings.Join(args[1:], " ")
		m.session.System = rest
		m.upsertSystemMessage(rest)
		if rest == "" {
			m.appendNotice("Cleared system message")
		} else {
			m.appendNotice("Set system message")
		}
		m.setNotice("system set")

	case "history":
		m.session.KeepHistory = true
		m.appendNotice("History enabled")
		m.setNotice("history on")

	case "nohistory":
		m.session.KeepHistory = false
		m.appendNotice("History disabled")
		m.setNotice("history off")

	case "wordwrap":
		m.session.WordWrap = true
		m.applyWordWrap()
		m.appendNotice("Word wrap enabled")
		m.setNotice("wordwrap on")

	case "nowordwrap":
		m.session.WordWrap = false
		m.applyWordWrap()
		m.appendNotice("Word wrap disabled")
		m.setNotice("wordwrap off")

	case "format":
		if len(args) < 2 || !strings.EqualFold(args[1], "json") {
			m.appendNotice("usage: /set format json")
			return
		}
		m.session.Format = "json"
		m.appendNotice("Set format to 'json'")
		m.setNotice("format json")

	case "noformat":
		m.session.Format = ""
		m.appendNotice("Format disabled")
		m.setNotice("format off")

	case "verbose":
		m.session.Verbose = true
		m.appendNotice("Verbose enabled")
		m.status = m.readyStatus()
		m.setNotice("verbose on")

	case "quiet":
		m.session.Verbose = false
		m.appendNotice("Verbose disabled")
		m.status = m.readyStatus()
		m.setNotice("quiet")

	case "think":
		// Level and bool are mutually exclusive in the chat request:
		// a level clears Think; a bare toggle clears ThinkLevel.
		m.session.ThinkLevel = ""
		if len(args) >= 2 {
			m.session.ThinkLevel = args[1]
			m.session.Think = nil
			m.appendNotice(fmt.Sprintf("Set think to '%s'", args[1]))
		} else {
			on := true
			m.session.Think = &on
			m.appendNotice("Thinking enabled")
		}
		m.setNotice("think set")

	case "nothink":
		off := false
		m.session.Think = &off
		m.session.ThinkLevel = ""
		m.appendNotice("Thinking disabled")
		m.setNotice("think off")

	default:
		m.appendNotice(usageSet)
	}
}

// upsertSystemMessage replaces any existing system rows so history has at most
// one leading system message matching session.System.
func (m *Model) upsertSystemMessage(system string) {
	filtered := m.history[:0]
	for _, msg := range m.history {
		if msg.Role != "system" {
			filtered = append(filtered, msg)
		}
	}
	m.history = filtered
	if system != "" {
		m.history = append([]ollama.Message{{Role: "system", Content: system}}, m.history...)
	}
}

func (m *Model) applyWordWrap() {
	wrap := m.renderWidth()
	_ = m.renderer.SetWidth(m.cfg.Style, wrap)
	m.refreshViewport(true)
}

// renderWidth is the Glamour wrap width. WordWrap off uses a huge width so
// soft-wrap is effectively disabled while hard line breaks in markdown remain.
func (m *Model) renderWidth() int {
	if !m.session.WordWrap {
		return 100_000
	}
	wrap := m.width - 4
	if wrap < 20 {
		wrap = 20
	}
	if m.cfg.Width > 0 && m.cfg.Width < wrap {
		wrap = m.cfg.Width
	}
	return wrap
}

func (m *Model) readyStatus() string {
	base := fmt.Sprintf("model %s · %s", m.cfg.Model, m.loadStateLabel())
	if m.session.Verbose && m.lastToksPerSec > 0 {
		return fmt.Sprintf("%s · %.1f tok/s", base, m.lastToksPerSec)
	}
	return base
}

func (m *Model) loadStateLabel() string {
	if m.modelLoaded {
		return "ready"
	}
	return "not loaded"
}

func (m *Model) refreshModelLoaded() {
	if m.client == nil {
		return
	}
	run, ok := chat.AsRunning(m.client)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	loaded, err := run.IsRunning(ctx, m.cfg.Model)
	if err != nil {
		return
	}
	m.modelLoaded = loaded
}

func (m *Model) appendNotice(text string) {
	m.transcript += m.styles.help.Render(text) + "\n\n"
	if m.ready {
		m.refreshViewport(true)
	}
}

func (m *Model) appendShowOutput(text string) {
	rendered := m.styles.help.Render(text)
	if out, err := m.renderer.Render("```\n" + text + "\n```"); err == nil {
		rendered = out
	}
	m.transcript += rendered + "\n\n"
	if m.ready {
		m.refreshViewport(true)
	}
}

func orEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
