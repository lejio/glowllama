package ui

import (
	"strconv"
	"strings"

	"github.com/geneni/glowllama/agent"
)

// shortcutsText is printed by /help shortcuts.
const shortcutsText = `Keybindings:
  Enter         Send / next suggestion page if args needed / newline in """ multiline
  """ … """     Multiline prompt (Ollama-compatible)
  Tab           Accept slash-command suggestion
  ↑ / ↓         Cycle suggestions (prefills input)
  Esc           Back one suggestion page
  ← / →         Previous / next submitted prompt (when not suggesting)
  Ctrl+J        Insert newline without sending
  Ctrl+C        Cancel generation / quit if idle
  Ctrl+D        Quit (when idle)
  PgUp / PgDn   Scroll the transcript`

// Nested suggestion topics for /show, /set, and /help.
var showTopics = []suggestEntry{
	{"info", "info", "Model details"},
	{"license", "license", "License text"},
	{"modelfile", "modelfile", "Modelfile"},
	{"parameters", "parameters", "Parameters"},
	{"system", "system", "System message"},
	{"template", "template", "Prompt template"},
}

var setTopics = []suggestEntry{
	{"parameter", "parameter [name] [value]", "Set model parameter"},
	{"system", "system [message]", "Set system message"},
	{"history", "history", "Keep chat history"},
	{"nohistory", "nohistory", "Stateless turns"},
	{"wordwrap", "wordwrap", "Enable wrap"},
	{"nowordwrap", "nowordwrap", "Disable wrap"},
	{"format", "format json", "Enable JSON format"},
	{"noformat", "noformat", "Disable format"},
	{"verbose", "verbose", "Show tok/s"},
	{"quiet", "quiet", "Hide tok/s"},
	{"think", "think [level]", "Enable thinking"},
	{"nothink", "nothink", "Disable thinking"},
}

var helpTopics = []suggestEntry{
	{"shortcuts", "shortcuts", "Keybindings"},
}

// builtinCommands returns the built-in slash commands registered into every
// Model via newCommandRegistry. Extension packs add ExtraCommands on top;
// names colliding with builtins replace the prior byName entry.
func builtinCommands() []Command {
	return []Command{
		{
			Names: []string{"/help", "/?"},
			Usage: "/help [topic]",
			Label: "Show command list",
			HelpLine: "/help, /?           Show this help message\n" +
				"  /help shortcuts     Show keybindings",
			Suggest: func(args []string, _ []string) []Suggestion {
				return suggestionsFromEntries(helpTopics, argPrefix(args))
			},
			Run: func(ctx CommandCtx, args []string) CommandResult {
				if len(args) == 1 && strings.EqualFold(args[0], "shortcuts") {
					ctx.AppendNotice(shortcutsText)
				} else if reg := ctx.m.registry; reg != nil {
					ctx.AppendNotice(reg.helpText())
				}
				return CommandResult{}
			},
		},
		{
			Names:    []string{"/clear"},
			Usage:    "/clear",
			Label:    "Clear session context",
			HelpLine: "/clear              Clear session context (keeps system message)",
			Run: func(ctx CommandCtx, _ []string) CommandResult {
				ctx.ClearSession()
				return CommandResult{}
			},
		},
		{
			Names:        []string{"/show"},
			Usage:        "/show [topic]",
			Label:        "Show model metadata",
			HelpLine:     "/show <topic>       Show model info (info, license, modelfile, parameters, system, template)",
			RequiresArgs: true,
			Suggest: func(args []string, _ []string) []Suggestion {
				return suggestionsFromEntries(showTopics, argPrefix(args))
			},
			Run: func(ctx CommandCtx, args []string) CommandResult {
				ctx.m.cmdShow(args)
				return CommandResult{}
			},
		},
		{
			Names:        []string{"/load"},
			Usage:        "/load [model]",
			Label:        "Switch model and clear chat",
			HelpLine:     "/load <model>       Switch model and clear chat",
			RequiresArgs: true,
			Suggest: func(args []string, models []string) []Suggestion {
				return modelSuggestions(models, argPrefix(args))
			},
			Run: func(ctx CommandCtx, args []string) CommandResult {
				ctx.m.cmdLoad(args)
				return CommandResult{}
			},
		},
		{
			Names:        []string{"/save"},
			Usage:        "/save [name]",
			Label:        "Create derived Ollama model",
			HelpLine:     "/save <name>        Create a derived Ollama model from this session",
			RequiresArgs: true,
			Run: func(ctx CommandCtx, args []string) CommandResult {
				ctx.m.cmdSave(args)
				return CommandResult{}
			},
		},
		{
			Names:        []string{"/set"},
			Usage:        "/set [option]",
			Label:        "Session options",
			HelpLine:     "/set …              Session options (parameter, system, history, format, think, …)",
			RequiresArgs: true,
			Suggest: func(args []string, _ []string) []Suggestion {
				return suggestionsFromEntries(setTopics, argPrefix(args))
			},
			Run: func(ctx CommandCtx, args []string) CommandResult {
				ctx.m.cmdSet(args)
				return CommandResult{}
			},
		},
		{
			Names:    []string{"/bye", "/exit", "/quit"},
			Usage:    "/bye",
			Label:    "Exit",
			HelpLine: "/bye, /exit, /quit  Exit",
			Run: func(CommandCtx, []string) CommandResult {
				return CommandResult{Quit: true}
			},
		},
		{
			Names:    []string{"/c", "/copy"},
			Usage:    "/c",
			Label:    "Copy last assistant reply",
			HelpLine: "/c, /copy           Copy last assistant reply",
			Run: func(ctx CommandCtx, args []string) CommandResult {
				if len(args) != 0 {
					ctx.SetNotice("usage: /c")
					return CommandResult{}
				}
				ctx.m.copyLastAssistant()
				return CommandResult{}
			},
		},
		{
			Names:    []string{"/y"},
			Usage:    "/y [n]",
			Label:    "Copy last or nth code fence",
			HelpLine: "/y [n]              Copy last or nth code fence",
			Run: func(ctx CommandCtx, args []string) CommandResult {
				if len(args) == 0 {
					ctx.m.copyCodeBlock(0)
					return CommandResult{}
				}
				if len(args) != 1 {
					ctx.SetNotice("usage: /y [n]")
					return CommandResult{}
				}
				n, err := strconv.Atoi(args[0])
				if err != nil || n < 1 {
					ctx.SetNotice("usage: /y [n]")
					return CommandResult{}
				}
				ctx.m.copyCodeBlock(n)
				return CommandResult{}
			},
		},
		{
			Names:        []string{"/agent"},
			Usage:        "/agent [id] [input…]",
			Label:        "List or run registered agents",
			HelpLine:     "/agent [id] […]     List or run extension agents (scaffold)",
			RequiresArgs: false,
			Suggest: func(args []string, _ []string) []Suggestion {
				if len(args) > 1 {
					return nil
				}
				prefix := argPrefix(args)
				var out []Suggestion
				for _, s := range agent.List() {
					if prefix == "" || strings.HasPrefix(strings.ToLower(s.ID), strings.ToLower(prefix)) {
						out = append(out, Suggestion{
							Completion: s.ID,
							Display:    s.ID,
							Label:      s.Label,
						})
					}
				}
				return out
			},
			Run: cmdAgent,
		},
	}
}

func argPrefix(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[len(args)-1]
}
