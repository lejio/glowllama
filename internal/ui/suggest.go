package ui

import (
	"strings"
)

type suggestion struct {
	Completion string // text inserted on Tab
	Display    string // list text (usage hint); falls back to Completion
	Label      string // short description
}

type suggestEntry struct {
	token string // completed token
	usage string // display usage; empty → token
	label string
}

func (e suggestEntry) display() string {
	if e.usage != "" {
		return e.usage
	}
	return e.token
}

var topLevelCommands = []suggestEntry{
	{"/help", "/help [topic]", "Show command list"},
	{"/?", "/?", "Show command list"},
	{"/clear", "/clear", "Clear session context"},
	{"/show", "/show [topic]", "Show model metadata"},
	{"/load", "/load [model]", "Switch model and clear chat"},
	{"/save", "/save [name]", "Create derived Ollama model"},
	{"/set", "/set [option]", "Session options"},
	{"/bye", "/bye", "Exit"},
	{"/exit", "/exit", "Exit"},
	{"/quit", "/quit", "Exit"},
	{"/c", "/c", "Copy last assistant reply"},
	{"/copy", "/copy", "Copy last assistant reply"},
	{"/y", "/y [n]", "Copy last or nth code fence"},
}

// commands that must take args before they can run (Enter drills into next suggestions).
var suggestRequiresArgs = map[string]bool{
	"/show": true,
	"/load": true,
	"/save": true,
	"/set":  true,
}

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

const maxSuggestVisible = 6

// slashSuggestions returns filtered completions for the current input line.
func slashSuggestions(input string, models []string) []suggestion {
	if input == "" || !strings.HasPrefix(input, "/") || strings.Contains(input, "\n") {
		return nil
	}

	fields := strings.Fields(input)
	hasTrailingSpace := len(input) > 0 && input[len(input)-1] == ' '

	if len(fields) == 0 {
		return filterEntries(topLevelCommands, "/")
	}

	cmd := strings.ToLower(fields[0])

	if len(fields) == 1 && !hasTrailingSpace {
		return filterEntries(topLevelCommands, fields[0])
	}

	prefix := ""
	if len(fields) >= 2 && !hasTrailingSpace {
		prefix = fields[len(fields)-1]
	}

	switch cmd {
	case "/show":
		if len(fields) > 2 || (len(fields) == 2 && hasTrailingSpace) {
			return nil
		}
		return filterEntries(showTopics, prefix)
	case "/set":
		if len(fields) > 2 || (len(fields) == 2 && hasTrailingSpace) {
			return nil
		}
		return filterEntries(setTopics, prefix)
	case "/help", "/?":
		if len(fields) > 2 || (len(fields) == 2 && hasTrailingSpace) {
			return nil
		}
		return filterEntries(helpTopics, prefix)
	case "/load":
		if len(fields) > 2 || (len(fields) == 2 && hasTrailingSpace) {
			return nil
		}
		return filterModelEntries(models, prefix)
	default:
		return nil
	}
}

func filterEntries(entries []suggestEntry, prefix string) []suggestion {
	prefix = strings.ToLower(prefix)
	var out []suggestion
	for _, e := range entries {
		if prefix == "" || strings.HasPrefix(strings.ToLower(e.token), prefix) {
			out = append(out, suggestion{
				Completion: e.token,
				Display:    e.display(),
				Label:      e.label,
			})
		}
	}
	return out
}

func filterModelEntries(models []string, prefix string) []suggestion {
	prefix = strings.ToLower(prefix)
	var out []suggestion
	for _, name := range models {
		if name == "" {
			continue
		}
		if prefix == "" || strings.HasPrefix(strings.ToLower(name), prefix) {
			out = append(out, suggestion{
				Completion: name,
				Display:    name,
				Label:      "Local model",
			})
		}
	}
	return out
}

// applySuggestion replaces the current token (or appends after a trailing space).
func applySuggestion(input string, s suggestion) string {
	if s.Completion == "" {
		return input
	}
	hasTrailingSpace := len(input) > 0 && input[len(input)-1] == ' '
	fields := strings.Fields(input)

	if len(fields) == 0 || (len(fields) == 1 && !hasTrailingSpace && strings.HasPrefix(s.Completion, "/")) {
		return s.Completion + " "
	}

	if hasTrailingSpace {
		return strings.TrimRight(input, " ") + " " + s.Completion + " "
	}

	if len(fields) == 1 {
		return s.Completion + " "
	}
	base := strings.Join(fields[:len(fields)-1], " ")
	return base + " " + s.Completion + " "
}

func suggestionIncomplete(s suggestion) bool {
	return strings.Contains(s.Display, "[")
}

func suggestionCommand(input string) string {
	fields := strings.Fields(input)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

// suggestParentInput returns the previous drill level for Esc back.
func suggestParentInput(input string) string {
	if input == "" {
		return input
	}
	trimmed := strings.TrimRight(input, " ")
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return ""
	}
	if strings.HasSuffix(input, " ") {
		if len(fields) == 1 {
			// "/show " → "/show" (top-level command match)
			return fields[0]
		}
		return strings.Join(fields[:len(fields)-1], " ") + " "
	}
	if len(fields) == 1 {
		return input
	}
	return strings.Join(fields[:len(fields)-1], " ") + " "
}
