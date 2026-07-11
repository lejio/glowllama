package ui

import (
	"strings"
)

type suggestion = Suggestion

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

const maxSuggestVisible = 6

// slashSuggestions returns filtered completions for the current input line.
func slashSuggestions(reg *commandRegistry, input string, models []string) []suggestion {
	if input == "" || !strings.HasPrefix(input, "/") || strings.Contains(input, "\n") {
		return nil
	}
	if reg == nil {
		reg = newCommandRegistry(nil)
	}

	fields := strings.Fields(input)
	hasTrailingSpace := len(input) > 0 && input[len(input)-1] == ' '

	if len(fields) == 0 {
		return filterSuggestions(reg.topLevelEntries(), "/")
	}

	cmd := strings.ToLower(fields[0])

	if len(fields) == 1 && !hasTrailingSpace {
		return filterSuggestions(reg.topLevelEntries(), fields[0])
	}

	c, ok := reg.lookup(cmd)
	if !ok || c.Suggest == nil {
		return nil
	}

	// One nested suggestion level: stop once a full arg is chosen.
	if len(fields) > 2 || (len(fields) == 2 && hasTrailingSpace) {
		return nil
	}

	args := fields[1:]
	return c.Suggest(args, models)
}

func filterSuggestions(entries []suggestEntry, prefix string) []suggestion {
	return suggestionsFromEntries(entries, prefix)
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
