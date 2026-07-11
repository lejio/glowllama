package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/geneni/glowllama/internal/ollama"
)

func TestSlashSuggestions(t *testing.T) {
	cases := []struct {
		in      string
		models  []string
		wantMin int
		has     string
		empty   bool
	}{
		{"/", nil, 5, "/help", false},
		{"/h", nil, 1, "/help", false},
		{"/help ", nil, 1, "shortcuts", false},
		{"/show i", nil, 1, "info", false},
		{"/set n", nil, 2, "nohistory", false},
		{"/load ", []string{"qwen3-coder:30b", "llama3.2:latest"}, 2, "qwen3-coder:30b", false},
		{"hello", nil, 0, "", true},
		{"/zzzz", nil, 0, "", true},
		{"/show info ", nil, 0, "", true},
	}
	for _, tc := range cases {
		got := slashSuggestions(tc.in, tc.models)
		if tc.empty {
			if len(got) != 0 {
				t.Errorf("%q: want empty, got %+v", tc.in, got)
			}
			continue
		}
		if len(got) < tc.wantMin {
			t.Errorf("%q: got %d suggestions, want >= %d", tc.in, len(got), tc.wantMin)
		}
		found := false
		for _, s := range got {
			if s.Completion == tc.has {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%q: missing %q in %+v", tc.in, tc.has, got)
		}
	}
}

func TestApplySuggestion(t *testing.T) {
	cases := []struct {
		in   string
		comp string
		want string
	}{
		{"/cl", "/clear", "/clear "},
		{"/show ", "info", "/show info "},
		{"/show i", "info", "/show info "},
		{"/set n", "nohistory", "/set nohistory "},
		{"/load ", "m:latest", "/load m:latest "},
	}
	for _, tc := range cases {
		got := applySuggestion(tc.in, suggestion{Completion: tc.comp})
		if got != tc.want {
			t.Errorf("apply(%q, %q) = %q, want %q", tc.in, tc.comp, got, tc.want)
		}
	}
}

func TestSuggestionDisplayUsage(t *testing.T) {
	got := slashSuggestions("/lo", nil)
	found := false
	for _, s := range got {
		if s.Completion == "/load" {
			found = true
			if s.Display != "/load [model]" {
				t.Fatalf("Display = %q", s.Display)
			}
			if s.Label == "" {
				t.Fatal("missing label")
			}
		}
	}
	if !found {
		t.Fatalf("missing /load in %+v", got)
	}
}

func TestCycleSuggestionPrefills(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/cl")
	m.refreshSuggestions()
	if len(m.suggestions) == 0 {
		t.Fatal("expected suggestions")
	}
	m.cycleSuggestion(1)
	if !strings.HasPrefix(m.textarea.Value(), "/clear") {
		t.Fatalf("prefill = %q", m.textarea.Value())
	}
	if !m.suggestNav {
		t.Fatal("expected suggestNav")
	}
}

func TestSlashSuggestTabCompletes(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/cl")
	m.refreshSuggestions()
	if len(m.suggestions) == 0 {
		t.Fatal("expected suggestions for /cl")
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	um := updated.(Model)
	if !strings.HasPrefix(um.textarea.Value(), "/clear") {
		t.Fatalf("after Tab got %q", um.textarea.Value())
	}
}

func TestEnterDrillsParameterizedSuggestion(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/show")
	m.refreshSuggestions()
	if len(m.suggestions) == 0 {
		t.Fatal("expected /show suggestion")
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if !strings.HasPrefix(um.textarea.Value(), "/show") {
		t.Fatalf("input = %q", um.textarea.Value())
	}
	found := false
	for _, s := range um.suggestions {
		if s.Completion == "info" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected topic suggestions after drill, got %+v", um.suggestions)
	}
	if strings.Contains(um.transcript, "usage:") {
		t.Fatalf("should not execute /show yet, transcript=%q", um.transcript)
	}
}

func TestEnterOnTopicRunsCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/show" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"details":{"family":"test","parameter_size":"1B"}}`))
	}))
	defer srv.Close()

	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.client = ollama.NewClient(srv.URL)
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/show ")
	m.refreshSuggestions()
	m.cycleSuggestion(1) // select info
	if !strings.Contains(m.textarea.Value(), "info") {
		t.Fatalf("prefill = %q", m.textarea.Value())
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if len(um.suggestions) != 0 {
		t.Fatalf("expected suggestions cleared, got %+v", um.suggestions)
	}
	if um.status != "show info" {
		t.Fatalf("status = %q", um.status)
	}
}

func TestEnterHelpWithoutNavStillRuns(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/help")
	m.refreshSuggestions()

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if !strings.Contains(um.transcript, "Available Commands") {
		t.Fatalf("expected help output, transcript=%q", um.transcript)
	}
}

func TestEnterHelpWithNavDrills(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/help")
	m.refreshSuggestions()
	m.cycleSuggestion(1)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if strings.Contains(um.transcript, "Available Commands") {
		t.Fatal("should drill, not run /help")
	}
	found := false
	for _, s := range um.suggestions {
		if s.Completion == "shortcuts" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected shortcuts, got %+v input=%q", um.suggestions, um.textarea.Value())
	}
}

func TestEscBacksSuggestionDrill(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/show")
	m.refreshSuggestions()

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if cmd != nil {
		// Enter drill should not quit
	}
	if len(um.suggestions) == 0 {
		t.Fatal("expected topics after drill")
	}

	updated, cmd = um.Update(tea.KeyMsg{Type: tea.KeyEsc})
	um = updated.(Model)
	if cmd != nil {
		t.Fatal("Esc should not quit during suggestion drill")
	}
	if strings.TrimSpace(um.textarea.Value()) != "/show" {
		t.Fatalf("after Esc input = %q", um.textarea.Value())
	}
	found := false
	for _, s := range um.suggestions {
		if s.Completion == "/show" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected /show suggestion after back, got %+v", um.suggestions)
	}
}

func TestEscDoesNotQuitWhenIdle(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("hello")
	m.refreshSuggestions()

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil {
		t.Fatal("Esc should not quit the TUI")
	}
}

func TestSuggestParentInput(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"/show ", "/show"},
		{"/show info ", "/show "},
		{"/set parameter ", "/set "},
		{"/show", "/show"},
		{"/show info", "/show "},
	}
	for _, tc := range cases {
		if got := suggestParentInput(tc.in); got != tc.want {
			t.Errorf("suggestParentInput(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEnterIncompleteSetParameterWaits(t *testing.T) {
	m := newTestModel(t)
	m.ready = true
	m.width = 80
	m.height = 24
	m.textarea = textarea.New()
	m.textarea.SetHeight(1)
	m.textarea.SetValue("/set ")
	m.refreshSuggestions()
	paramIdx := -1
	for i, s := range m.suggestions {
		if s.Completion == "parameter" {
			paramIdx = i
			break
		}
	}
	if paramIdx < 0 {
		t.Fatal("missing parameter suggestion")
	}
	m.suggestDraft = m.textarea.Value()
	m.suggestNav = true
	m.suggestIdx = paramIdx
	m.textarea.SetValue(applySuggestion(m.suggestDraft, m.suggestions[paramIdx]))

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if !strings.HasPrefix(strings.TrimSpace(um.textarea.Value()), "/set parameter") {
		t.Fatalf("input = %q", um.textarea.Value())
	}
	if strings.Contains(um.transcript, "Available Commands") {
		t.Fatalf("should not execute yet, transcript=%q", um.transcript)
	}
}

