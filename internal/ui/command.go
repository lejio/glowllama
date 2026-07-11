package ui

import (
	"fmt"
	"strings"
)

// Suggestion is a Tab/↑↓ slash completion entry.
type Suggestion struct {
	Completion string // text inserted on Tab
	Display    string // list text (usage hint); falls back to Completion
	Label      string // short description
}

// CommandResult is returned by a slash command handler.
type CommandResult struct {
	Quit bool // true → exit the TUI (/bye, /exit, /quit)
}

// CommandCtx is the narrow surface slash handlers may use without reaching
// into Model fields directly.
type CommandCtx struct {
	m *Model
}

// Model returns the underlying TUI model for handlers that need deeper access.
// Prefer the helper methods on CommandCtx when possible.
func (c CommandCtx) Model() *Model { return c.m }

// SetNotice replaces the ephemeral status-feedback line above the status bar.
func (c CommandCtx) SetNotice(s string) { c.m.setNotice(s) }

// AppendNotice adds styled text into the transcript (durable, scrollable).
func (c CommandCtx) AppendNotice(s string) { c.m.appendNotice(s) }

// SetError shows a red error line under the transcript until cleared.
func (c CommandCtx) SetError(s string) { c.m.showErr = s }

// ClearSession clears chat history and transcript (keeps system message).
func (c CommandCtx) ClearSession() { c.m.clearSession() }

// Command describes a slash command (dispatch, suggestions, and /help).
type Command struct {
	Names        []string // e.g. "/c", "/copy"
	Usage        string   // shown in /help and suggestions
	Label        string   // short description
	HelpLine     string   // optional full /help line; empty → derived from Names+Label
	RequiresArgs bool     // Enter drills instead of running when args still needed
	Suggest      func(args []string, models []string) []Suggestion // optional nested
	Run          func(ctx CommandCtx, args []string) CommandResult
}

// commandRegistry maps slash names to Command and builds /help + top-level suggestions.
type commandRegistry struct {
	commands []Command
	byName   map[string]int // name → index in commands
}

func newCommandRegistry(extra []Command) *commandRegistry {
	r := &commandRegistry{byName: make(map[string]int)}
	for _, c := range builtinCommands() {
		r.add(c)
	}
	for _, c := range extra {
		r.add(c)
	}
	return r
}

func (r *commandRegistry) add(c Command) {
	if len(c.Names) == 0 || c.Run == nil {
		return
	}
	idx := len(r.commands)
	r.commands = append(r.commands, c)
	for _, name := range c.Names {
		name = strings.ToLower(name)
		r.byName[name] = idx
	}
}

func (r *commandRegistry) lookup(name string) (Command, bool) {
	if r == nil {
		return Command{}, false
	}
	idx, ok := r.byName[strings.ToLower(name)]
	if !ok {
		return Command{}, false
	}
	return r.commands[idx], true
}

func (r *commandRegistry) requiresArgs(name string) bool {
	c, ok := r.lookup(name)
	return ok && c.RequiresArgs
}

func (r *commandRegistry) topLevelEntries() []suggestEntry {
	if r == nil {
		return nil
	}
	out := make([]suggestEntry, 0, len(r.commands)*2)
	seen := make(map[string]bool)
	for _, c := range r.commands {
		usage := c.Usage
		if usage == "" {
			usage = c.Names[0]
		}
		for _, name := range c.Names {
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, suggestEntry{
				token: name,
				usage: usageForAlias(name, c),
				label: c.Label,
			})
		}
	}
	return out
}

// usageForAlias picks a suggestion usage string for a specific alias.
// Primary name gets Command.Usage; short aliases stay short unless Usage
// already starts with that alias (so "/c" does not show "/c [unused]").
func usageForAlias(name string, c Command) string {
	if len(c.Names) == 0 {
		return name
	}
	if strings.EqualFold(name, c.Names[0]) && c.Usage != "" {
		return c.Usage
	}
	// Secondary aliases: keep short unless Usage is specifically for them.
	if name == "/?" {
		return "/?"
	}
	if name == "/copy" || name == "/exit" || name == "/quit" {
		return name
	}
	if c.Usage != "" && strings.HasPrefix(c.Usage, name) {
		return c.Usage
	}
	return name
}

func (r *commandRegistry) helpText() string {
	var b strings.Builder
	b.WriteString("Available Commands:\n")
	if r != nil {
		for _, c := range r.commands {
			if c.HelpLine != "" {
				b.WriteString("  ")
				b.WriteString(c.HelpLine)
				b.WriteByte('\n')
				continue
			}
			names := strings.Join(c.Names, ", ")
			label := c.Label
			if label == "" {
				label = c.Usage
			}
			fmt.Fprintf(&b, "  %-18s  %s\n", names, label)
		}
	}
	b.WriteString("\nMultiline: type \"\"\" then Enter, paste or write, end with \"\"\" on its own (or same line).\n")
	b.WriteString("Context: header ring shows used/max tokens after each reply (prompt + generation vs num_ctx).")
	return b.String()
}

func suggestionsFromEntries(entries []suggestEntry, prefix string) []Suggestion {
	prefix = strings.ToLower(prefix)
	var out []Suggestion
	for _, e := range entries {
		if prefix == "" || strings.HasPrefix(strings.ToLower(e.token), prefix) {
			out = append(out, Suggestion{
				Completion: e.token,
				Display:    e.display(),
				Label:      e.label,
			})
		}
	}
	return out
}

func modelSuggestions(models []string, prefix string) []Suggestion {
	prefix = strings.ToLower(prefix)
	var out []Suggestion
	for _, name := range models {
		if name == "" {
			continue
		}
		if prefix == "" || strings.HasPrefix(strings.ToLower(name), prefix) {
			out = append(out, Suggestion{
				Completion: name,
				Display:    name,
				Label:      "Local model",
			})
		}
	}
	return out
}
