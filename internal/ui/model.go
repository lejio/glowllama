package ui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/geneni/glowllama/internal/ollama"
	"github.com/geneni/glowllama/internal/render"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	userStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	asstStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	errStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	helpStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	statusStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	ruleStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	suggestStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	suggestActive = lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Bold(true)
)

// streamEvent is one unit from the Ollama stream goroutine.
type streamEvent struct {
	token           string
	thinking        string
	done            bool
	err             error
	promptEvalCount int
	evalCount       int
	evalDuration    int64
	tokensPerSec    float64
}

// streamPhase is the live status phase while a reply is in flight.
type streamPhase int

const (
	phaseIdle streamPhase = iota
	phaseLoading
	phaseThinking
	phaseGenerating
)

// Config holds startup options for the chat TUI.
type Config struct {
	Model  string
	Style  string
	Width  int
	Host   string
	Client *ollama.Client
}

// Model is the Bubble Tea chat application.
type Model struct {
	cfg      Config
	client   *ollama.Client
	renderer *render.Markdown

	viewport viewport.Model
	textarea textarea.Model
	spinner  spinner.Model

	history []ollama.Message
	session session

	// Frozen rendered transcript (completed turns).
	transcript string

	// In-flight assistant raw markdown.
	streaming    bool
	streamPhase  streamPhase
	streamRaw    string
	streamCancel context.CancelFunc
	events       <-chan streamEvent

	streamStart    time.Time
	approxTokens   int
	lastToksPerSec float64

	ctxUsed int // prompt_eval_count + eval_count from last turn
	ctxMax  int // effective num_ctx

	multiline bool

	// Submitted prompt/command recall (← older, → newer).
	inputHist []string
	histIdx   int // -1 = editing live draft
	histDraft string

	suggestions  []suggestion
	suggestIdx   int
	suggestDraft string // typed prefix while ↑/↓ browsing
	suggestNav   bool   // true while cycling suggestions
	suggestStack []string // prior inputs for Esc back through drills
	localModels  []string

	width   int
	height  int
	ready   bool
	status  string
	notice  string // ephemeral command feedback above status
	showErr string

	// True when cfg.Model appears in Ollama GET /api/ps (weights in memory).
	modelLoaded bool
}

// New creates the chat UI model.
func New(cfg Config) (*Model, error) {
	client := cfg.Client
	if client == nil {
		client = ollama.NewClient(cfg.Host)
	}

	width := cfg.Width
	if width <= 0 {
		width = 80
	}
	renderer, err := render.New(render.Options{
		Style: cfg.Style,
		Width: width - 4,
	})
	if err != nil {
		return nil, err
	}

	ta := textarea.New()
	ta.Placeholder = "Ask anything… (/help for commands)"
	ta.Focus()
	ta.Prompt = "❯ "
	ta.CharLimit = 0
	ta.SetHeight(1)
	ta.ShowLineNumbers = false
	ta.KeyMap.InsertNewline.SetEnabled(false)
	ta.MaxWidth = 0 // no cap; follow terminal width
	applyTextareaStyles(&ta, width)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("212"))

	m := &Model{
		cfg:      cfg,
		client:   client,
		renderer: renderer,
		textarea: ta,
		spinner:  sp,
		session:  newSession(),
		histIdx:  -1,
	}
	m.fetchAndRefreshContextMax()
	m.refreshLocalModels()
	m.refreshModelLoaded()
	m.status = m.readyStatus()
	return m, nil
}

// applyTextareaStyles paints the input row with a solid background.
func applyTextareaStyles(ta *textarea.Model, width int) {
	_ = width
	bg := lipgloss.AdaptiveColor{Light: "255", Dark: "236"}
	base := lipgloss.NewStyle().Background(bg)
	prompt := lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Background(bg)
	placeholder := lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Background(bg)
	text := lipgloss.NewStyle().Background(bg)
	cursorLine := lipgloss.NewStyle().Background(bg)

	ta.FocusedStyle.Base = base
	ta.FocusedStyle.Prompt = prompt
	ta.FocusedStyle.Placeholder = placeholder
	ta.FocusedStyle.Text = text
	ta.FocusedStyle.CursorLine = cursorLine

	ta.BlurredStyle.Base = base
	ta.BlurredStyle.Prompt = prompt.Foreground(lipgloss.Color("244"))
	ta.BlurredStyle.Placeholder = placeholder
	ta.BlurredStyle.Text = text.Foreground(lipgloss.Color("245"))
	ta.BlurredStyle.CursorLine = cursorLine
}

// padInputLine extends each input row to the full terminal width with background.
func padInputLine(view string, width int) string {
	if width <= 0 {
		return view
	}
	bg := lipgloss.NewStyle().Background(lipgloss.AdaptiveColor{Light: "255", Dark: "236"})
	trimNL := strings.HasSuffix(view, "\n")
	body := strings.TrimRight(view, "\n")
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		// Bubbles' placeholder view often pads with plain spaces after \x1b[0m,
		// which inflate lipgloss.Width but paint no background. Strip those so
		// we can re-pad with a styled background.
		line = stripTrailingUnstyled(line)
		w := lipgloss.Width(line)
		if w < width {
			line += bg.Render(strings.Repeat(" ", width-w))
		}
		lines[i] = line
	}
	out := strings.Join(lines, "\n")
	if trimNL {
		out += "\n"
	}
	return out
}

// stripTrailingUnstyled removes trailing spaces and reset sequences that sit
// outside styled content.
func stripTrailingUnstyled(s string) string {
	for {
		t := strings.TrimRight(s, " \t")
		if strings.HasSuffix(t, "\x1b[0m") {
			s = strings.TrimSuffix(t, "\x1b[0m")
			continue
		}
		return t
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, m.spinner.Tick)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.refreshSuggestions()
		m.layoutViewport()
		m.textarea.SetWidth(msg.Width)
		applyTextareaStyles(&m.textarea, msg.Width)
		_ = m.renderer.SetWidth(m.cfg.Style, m.renderWidth())
		m.refreshViewport(true)
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			if m.streaming {
				m.cancelStream()
				return m, waitStreamEvent(m.events)
			}
			return m, tea.Quit
		case tea.KeyEsc:
			if m.suggestBack() {
				return m, nil
			}
			return m, nil
		case tea.KeyCtrlD:
			if !m.streaming {
				return m, tea.Quit
			}
		case tea.KeyCtrlJ:
			m.textarea.InsertString("\n")
			m.syncTextareaHeight()
			m.refreshSuggestions()
			return m, nil
		case tea.KeyUp:
			if !m.streaming && len(m.suggestions) > 0 {
				m.cycleSuggestion(-1)
				return m, nil
			}
		case tea.KeyDown:
			if !m.streaming && len(m.suggestions) > 0 {
				m.cycleSuggestion(1)
				return m, nil
			}
		case tea.KeyTab:
			if !m.streaming && len(m.suggestions) > 0 {
				idx := m.suggestIdx
				if idx < 0 || idx >= len(m.suggestions) {
					idx = 0
				}
				draft := m.suggestDraft
				if !m.suggestNav || draft == "" {
					draft = m.textarea.Value()
				}
				next := applySuggestion(draft, m.suggestions[idx])
				if len(slashSuggestions(next, m.localModels)) > 0 {
					m.pushSuggestDrill(draft)
				}
				m.textarea.SetValue(next)
				m.suggestNav = false
				m.suggestDraft = ""
				m.syncTextareaHeight()
				m.refreshSuggestions()
				m.layoutViewport()
				return m, nil
			}
		case tea.KeyLeft:
			if !m.streaming && len(m.suggestions) == 0 {
				m.recallInput(-1)
				return m, nil
			}
			if len(m.suggestions) > 0 {
				return m, nil
			}
		case tea.KeyRight:
			if !m.streaming && len(m.suggestions) == 0 {
				m.recallInput(1)
				return m, nil
			}
			if len(m.suggestions) > 0 {
				return m, nil
			}
		case tea.KeyEnter:
			if m.streaming {
				return m, nil
			}
			return m.handleEnter()
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.streaming {
			m.status = m.streamingStatus()
			cmds = append(cmds, cmd)
		}

	case streamTokenMsg:
		m.applyStreamDelta(msg)
		m.status = m.streamingStatus()
		m.refreshViewport(false)
		cmds = append(cmds, waitStreamEvent(m.events), m.spinner.Tick)

	case streamDoneMsg:
		m.finalizeStream(msg.EvalCount)
		m.streaming = false
		m.streamPhase = phaseIdle
		m.streamCancel = nil
		m.events = nil
		if msg.TokensPerSec > 0 {
			m.lastToksPerSec = msg.TokensPerSec
		}
		if msg.PromptEvalCount > 0 || msg.EvalCount > 0 {
			m.ctxUsed = msg.PromptEvalCount + msg.EvalCount
		}
		// A completed turn means the model was resident for the request.
		m.modelLoaded = true
		m.refreshModelLoaded()
		m.status = m.readyStatus()
		m.approxTokens = 0
		m.refreshViewport(true)

	case streamCancelMsg:
		if m.streamRaw != "" {
			m.finalizeStream(0)
		}
		m.streaming = false
		m.streamPhase = phaseIdle
		m.streamRaw = ""
		m.streamCancel = nil
		m.events = nil
		m.approxTokens = 0
		m.refreshModelLoaded()
		m.status = "canceled · " + m.loadStateLabel()
		m.refreshViewport(true)

	case streamErrMsg:
		m.streaming = false
		m.streamPhase = phaseIdle
		m.streamCancel = nil
		m.events = nil
		m.approxTokens = 0
		m.showErr = msg.Err.Error()
		if m.streamRaw != "" {
			m.finalizeStream(0)
		} else {
			m.streamRaw = ""
		}
		m.refreshModelLoaded()
		m.status = "error · " + m.loadStateLabel()
		m.refreshViewport(true)
	}

	if !m.streaming {
		var cmd tea.Cmd
		before := m.textarea.Value()
		m.textarea, cmd = m.textarea.Update(msg)
		cmds = append(cmds, cmd)
		m.syncTextareaHeight()
		if m.textarea.Value() != before {
			m.suggestNav = false
			m.suggestDraft = ""
		}
		m.refreshSuggestions()
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// View implements tea.Model.
func (m Model) View() string {
	if !m.ready {
		return "\n  Initializing…"
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render("glowllama") + "  " + statusStyle.Render(m.cfg.Model))
	if meter := m.contextMeterView(); meter != "" {
		b.WriteString("  " + meter)
	}
	b.WriteString("\n")
	b.WriteString(m.viewport.View())
	b.WriteString("\n")
	if m.showErr != "" {
		b.WriteString(errStyle.Render("error: "+m.showErr) + "\n")
	}
	b.WriteString(padInputLine(m.textarea.View(), m.width))
	if sug := m.suggestionsView(); sug != "" {
		b.WriteString("\n")
		b.WriteString(sug)
	}
	if m.notice != "" {
		b.WriteString("\n")
		b.WriteString(statusStyle.Render(m.notice))
	}
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(statusStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) welcome() string {
	return helpStyle.Render(fmt.Sprintf(
		"Connected to Ollama · chatting with %s\nMarkdown streams live via Glamour (Glow's renderer).\nType /help for commands · \"\"\" … \"\"\" for multiline.\n",
		m.cfg.Model,
	))
}

func (m *Model) streamingStatus() string {
	switch m.streamPhase {
	case phaseLoading:
		return m.spinner.View() + " loading model…"
	case phaseThinking:
		return m.spinner.View() + " thinking…"
	case phaseGenerating:
		elapsed := time.Since(m.streamStart).Seconds()
		rate := 0.0
		if elapsed > 0.05 && m.approxTokens > 0 {
			rate = float64(m.approxTokens) / elapsed
			m.lastToksPerSec = rate
		}
		if m.session.Verbose && rate > 0 {
			return fmt.Sprintf("%s %.1f tok/s · ~%d tokens", m.spinner.View(), rate, m.approxTokens)
		}
		return m.spinner.View() + " generating…"
	default:
		return m.spinner.View() + " thinking…"
	}
}

func (m *Model) applyStreamDelta(msg streamTokenMsg) {
	if m.streamPhase == phaseLoading {
		m.streamPhase = phaseThinking
	}
	if msg.Thinking != "" {
		m.streamPhase = phaseThinking
	}
	if msg.Content == "" {
		// Empty content ticks must not flip status to generating.
		return
	}
	m.streamPhase = phaseGenerating
	m.streamRaw += msg.Content
	m.approxTokens += utf8.RuneCountInString(msg.Content)
}

func (m *Model) startPrompt(prompt string) (tea.Model, tea.Cmd) {
	m.clearNotice()
	m.showErr = ""
	m.multiline = false
	m.textarea.Reset()
	m.syncTextareaHeight()
	m.history = append(m.history, ollama.Message{Role: "user", Content: prompt})

	userBlock := m.roleHeader("You", userStyle, estimateTokens(prompt), true) + prompt + "\n\n"
	m.transcript += userBlock

	m.streaming = true
	m.streamRaw = ""
	m.approxTokens = 0
	m.streamStart = time.Now()
	if !m.modelLoaded {
		m.streamPhase = phaseLoading
	} else {
		m.streamPhase = phaseThinking
	}
	m.status = m.streamingStatus()
	m.refreshViewport(true)

	ctx, cancel := context.WithCancel(context.Background())
	m.streamCancel = cancel

	ch := make(chan streamEvent, 64)
	m.events = ch

	client := m.client
	model := m.cfg.Model
	msgs := m.messagesForChat()
	opts := ollama.ChatOptions{
		Format: m.session.Format,
		Think:  m.session.chatThink(),
	}
	if len(m.session.Options) > 0 {
		opts.Options = m.session.Options
	}

	go runStream(ctx, client, model, msgs, opts, ch)

	return *m, tea.Batch(m.spinner.Tick, waitStreamEvent(ch))
}

func (m *Model) handleEnter() (tea.Model, tea.Cmd) {
	if !m.multiline && m.acceptSuggestionOnEnter() {
		return *m, nil
	}

	raw := m.textarea.Value()
	m.clearSuggestions()

	if m.multiline {
		if before, ok := strings.CutSuffix(raw, `"""`); ok {
			m.multiline = false
			prompt := strings.TrimRight(before, "\r\n")
			m.textarea.Reset()
			m.syncTextareaHeight()
			m.status = m.readyStatus()
			if strings.TrimSpace(prompt) == "" {
				return *m, nil
			}
			return m.dispatchPrompt(prompt)
		}
		m.textarea.InsertString("\n")
		m.syncTextareaHeight()
		m.status = `multiline · """ to end`
		return *m, nil
	}

	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, `"""`) {
		rest := strings.TrimPrefix(trimmed, `"""`)
		if body, ok := strings.CutSuffix(rest, `"""`); ok {
			m.textarea.Reset()
			m.syncTextareaHeight()
			if strings.TrimSpace(body) == "" {
				return *m, nil
			}
			return m.dispatchPrompt(body)
		}
		m.multiline = true
		m.textarea.SetValue(rest)
		m.syncTextareaHeight()
		m.status = `multiline · """ to end`
		return *m, nil
	}

	if trimmed == "" {
		return *m, nil
	}
	return m.dispatchPrompt(trimmed)
}

// acceptSuggestionOnEnter drills into the next suggestion page for parameterized
// commands, or accepts free-form arg placeholders without running. Returns true
// when Enter should not execute the line yet.
func (m *Model) acceptSuggestionOnEnter() bool {
	if len(m.suggestions) == 0 {
		return false
	}
	idx := m.suggestIdx
	if idx < 0 || idx >= len(m.suggestions) {
		idx = 0
	}
	s := m.suggestions[idx]

	draft := m.textarea.Value()
	if m.suggestNav && m.suggestDraft != "" {
		draft = m.suggestDraft
	}
	next := applySuggestion(draft, s)
	more := slashSuggestions(next, m.localModels)

	if len(more) > 0 {
		cmd := suggestionCommand(next)
		// Drill when the user is cycling, or the command requires args.
		// Optional-arg commands (e.g. /help) still run on Enter if not navigating.
		if m.suggestNav || suggestRequiresArgs[cmd] {
			m.pushSuggestDrill(draft)
			m.textarea.SetValue(next)
			m.suggestNav = false
			m.suggestDraft = ""
			m.syncTextareaHeight()
			m.refreshSuggestions()
			m.layoutViewport()
			return true
		}
		return false
	}

	if suggestionIncomplete(s) {
		// Placeholders remain (e.g. /save [name], /set parameter …) — don't run.
		m.pushSuggestDrill(draft)
		m.textarea.SetValue(next)
		m.suggestNav = false
		m.suggestDraft = ""
		m.suggestions = nil
		m.suggestIdx = 0
		m.syncTextareaHeight()
		m.layoutViewport()
		return true
	}

	// Leaf suggestion: commit it into the input, then let handleEnter run it.
	m.textarea.SetValue(next)
	m.suggestNav = false
	m.suggestDraft = ""
	return false
}

func (m *Model) dispatchPrompt(prompt string) (tea.Model, tea.Cmd) {
	m.pushInputHistory(prompt)
	if strings.HasPrefix(prompt, "/") {
		handled, quit := m.handleSlash(prompt)
		if quit {
			return *m, tea.Quit
		}
		if handled {
			m.syncTextareaHeight()
			return *m, nil
		}
	}
	return m.startPrompt(prompt)
}

func (m *Model) pushInputHistory(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return
	}
	if n := len(m.inputHist); n > 0 && m.inputHist[n-1] == prompt {
		m.histIdx = -1
		m.histDraft = ""
		return
	}
	m.inputHist = append(m.inputHist, prompt)
	m.histIdx = -1
	m.histDraft = ""
}

// recallInput steps through submitted prompts: delta -1 = older, +1 = newer.
func (m *Model) recallInput(delta int) {
	if len(m.inputHist) == 0 {
		return
	}
	if m.histIdx < 0 {
		if delta < 0 {
			m.histDraft = m.textarea.Value()
			m.histIdx = len(m.inputHist) - 1
		} else {
			return
		}
	} else {
		next := m.histIdx + delta
		if next < 0 {
			return
		}
		if next >= len(m.inputHist) {
			m.histIdx = -1
			m.textarea.SetValue(m.histDraft)
			m.syncTextareaHeight()
			return
		}
		m.histIdx = next
	}
	m.textarea.SetValue(m.inputHist[m.histIdx])
	m.syncTextareaHeight()
}

func (m *Model) layoutViewport() {
	headerHeight := 2
	inputH := m.textarea.Height()
	if inputH < 1 {
		inputH = 1
	}
	suggestH := m.suggestionLines()
	footerHeight := inputH + suggestH + 1 // textarea + optional suggestions + status
	if m.showErr != "" {
		footerHeight++
	}
	if m.notice != "" {
		footerHeight++
	}
	if m.status != "" {
		footerHeight++
	}
	viewportHeight := m.height - headerHeight - footerHeight
	if viewportHeight < 3 {
		viewportHeight = 3
	}
	if !m.ready {
		m.viewport = viewport.New(m.width, viewportHeight)
		m.viewport.SetContent(m.welcome())
		m.ready = true
	} else {
		m.viewport.Width = m.width
		m.viewport.Height = viewportHeight
	}
}

func (m *Model) syncTextareaHeight() {
	lines := strings.Count(m.textarea.Value(), "\n") + 1
	if m.multiline && lines < 2 {
		lines = 2
	}
	if lines < 1 {
		lines = 1
	}
	if lines > 8 {
		lines = 8
	}
	if m.textarea.Height() != lines {
		m.textarea.SetHeight(lines)
		if m.ready && m.height > 0 {
			m.layoutViewport()
		}
	}
}

func (m *Model) refreshSuggestions() {
	if m.streaming || m.multiline {
		m.clearSuggestions()
		return
	}
	// Keep the filtered list stable while ↑/↓ browsing a prefilled line.
	if m.suggestNav && len(m.suggestions) > 0 {
		return
	}
	prev := ""
	if len(m.suggestions) > 0 && m.suggestIdx >= 0 && m.suggestIdx < len(m.suggestions) {
		prev = m.suggestions[m.suggestIdx].Completion
	}
	m.suggestions = slashSuggestions(m.textarea.Value(), m.localModels)
	m.suggestIdx = 0
	if prev != "" {
		for i, s := range m.suggestions {
			if s.Completion == prev {
				m.suggestIdx = i
				break
			}
		}
	}
	if m.ready && m.height > 0 {
		m.layoutViewport()
	}
}

func (m *Model) clearSuggestions() {
	m.suggestions = nil
	m.suggestIdx = 0
	m.suggestNav = false
	m.suggestDraft = ""
	m.suggestStack = nil
}

func (m *Model) pushSuggestDrill(from string) {
	m.suggestStack = append(m.suggestStack, from)
}

// suggestBack steps out one parameterized suggestion page. Returns true if handled.
func (m *Model) suggestBack() bool {
	if len(m.suggestStack) > 0 {
		prev := m.suggestStack[len(m.suggestStack)-1]
		m.suggestStack = m.suggestStack[:len(m.suggestStack)-1]
		m.textarea.SetValue(prev)
		m.suggestNav = false
		m.suggestDraft = ""
		m.syncTextareaHeight()
		m.refreshSuggestions()
		m.layoutViewport()
		return true
	}

	if len(m.suggestions) == 0 {
		return false
	}
	cur := m.textarea.Value()
	parent := suggestParentInput(cur)
	if parent == cur {
		return false
	}
	// Only treat as drill-back when the parent still has slash suggestions.
	if len(slashSuggestions(parent, m.localModels)) == 0 {
		return false
	}
	m.textarea.SetValue(parent)
	m.suggestNav = false
	m.suggestDraft = ""
	m.syncTextareaHeight()
	m.refreshSuggestions()
	m.layoutViewport()
	return true
}

// cycleSuggestion moves the highlight and prefills the input.
func (m *Model) cycleSuggestion(delta int) {
	n := len(m.suggestions)
	if n == 0 {
		return
	}
	if !m.suggestNav {
		m.suggestDraft = m.textarea.Value()
		m.suggestNav = true
		if delta < 0 {
			m.suggestIdx = n - 1
		}
		// delta > 0 on first press: keep idx 0 and prefill it
	} else {
		m.suggestIdx += delta
		if m.suggestIdx < 0 {
			m.suggestIdx = n - 1
		} else if m.suggestIdx >= n {
			m.suggestIdx = 0
		}
	}
	m.textarea.SetValue(applySuggestion(m.suggestDraft, m.suggestions[m.suggestIdx]))
	m.syncTextareaHeight()
}

func (m *Model) suggestionLines() int {
	n := len(m.suggestions)
	if n == 0 {
		return 0
	}
	if n > maxSuggestVisible {
		return maxSuggestVisible
	}
	return n
}

func (m *Model) suggestionsView() string {
	n := m.suggestionLines()
	if n == 0 {
		return ""
	}
	start := 0
	if m.suggestIdx >= maxSuggestVisible {
		start = m.suggestIdx - maxSuggestVisible + 1
	}
	end := start + n
	if end > len(m.suggestions) {
		end = len(m.suggestions)
		start = end - n
		if start < 0 {
			start = 0
		}
	}
	var b strings.Builder
	for i := start; i < end; i++ {
		s := m.suggestions[i]
		disp := s.Display
		if disp == "" {
			disp = s.Completion
		}
		line := fmt.Sprintf("%-28s %s", disp, s.Label)
		if i == m.suggestIdx {
			b.WriteString(suggestActive.Render("› "+line))
		} else {
			b.WriteString(suggestStyle.Render("  "+line))
		}
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (m *Model) refreshLocalModels() {
	if m.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tags, err := m.client.List(ctx)
	if err != nil {
		return
	}
	names := make([]string, 0, len(tags))
	for _, t := range tags {
		name := t.Name
		if name == "" {
			name = t.Model
		}
		if name != "" {
			names = append(names, name)
		}
	}
	m.localModels = names
}

func (m *Model) messagesForChat() []ollama.Message {
	if m.session.KeepHistory {
		return append([]ollama.Message(nil), m.history...)
	}
	var out []ollama.Message
	if m.session.System != "" {
		out = append(out, ollama.Message{Role: "system", Content: m.session.System})
	}
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].Role == "user" {
			out = append(out, m.history[i])
			break
		}
	}
	return out
}

func (m *Model) copyLastAssistant() {
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].Role == "assistant" && m.history[i].Content != "" {
			if err := clipboard.WriteAll(m.history[i].Content); err != nil {
				m.showErr = "clipboard: " + err.Error()
				m.setNotice("copy failed")
				return
			}
			m.setNotice("copied last reply")
			return
		}
	}
	m.setNotice("nothing to copy")
}

// copyCodeBlock copies a fenced block from the newest assistant message that has fences.
// index 0 means the last fence; index >= 1 is 1-based.
func (m *Model) copyCodeBlock(index int) {
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].Role != "assistant" || m.history[i].Content == "" {
			continue
		}
		fences := render.ExtractFences(m.history[i].Content)
		if len(fences) == 0 {
			continue
		}
		chosen := index
		if index == 0 {
			chosen = len(fences)
		}
		if chosen < 1 || chosen > len(fences) {
			m.setNotice(fmt.Sprintf("no code block %d (have %d)", chosen, len(fences)))
			return
		}
		if err := clipboard.WriteAll(fences[chosen-1].Code); err != nil {
			m.showErr = "clipboard: " + err.Error()
			m.setNotice("copy failed")
			return
		}
		m.setNotice(fmt.Sprintf("copied code block (%d/%d)", chosen, len(fences)))
		return
	}
	m.setNotice("no code block to copy")
}

func runStream(ctx context.Context, client *ollama.Client, model string, msgs []ollama.Message, opts ollama.ChatOptions, ch chan<- streamEvent) {
	defer close(ch)
	err := client.StreamChat(ctx, model, msgs, opts, func(chunk ollama.Chunk) error {
		thinking := chunk.Message.Thinking
		content := chunk.Message.Content
		if thinking != "" || content != "" {
			select {
			case ch <- streamEvent{token: content, thinking: thinking}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if chunk.Done {
			select {
			case ch <- streamEvent{
				done:            true,
				promptEvalCount: chunk.PromptEvalCount,
				evalCount:       chunk.EvalCount,
				evalDuration:    chunk.EvalDuration,
				tokensPerSec:    chunk.TokensPerSecond(),
			}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			select {
			case ch <- streamEvent{err: context.Canceled}:
			default:
			}
			return
		}
		select {
		case ch <- streamEvent{err: err}:
		case <-ctx.Done():
		}
	}
}

func waitStreamEvent(ch <-chan streamEvent) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return streamDoneMsg{}
		}
		if ev.err != nil {
			if ev.err == context.Canceled {
				return streamCancelMsg{}
			}
			return streamErrMsg{Err: ev.err}
		}
		if ev.done {
			return streamDoneMsg{
				PromptEvalCount: ev.promptEvalCount,
				EvalCount:       ev.evalCount,
				EvalDuration:    ev.evalDuration,
				TokensPerSec:    ev.tokensPerSec,
			}
		}
		return streamTokenMsg{Content: ev.token, Thinking: ev.thinking}
	}
}

func (m *Model) cancelStream() {
	if m.streamCancel != nil {
		m.streamCancel()
	}
}

func (m *Model) finalizeStream(evalCount int) {
	content := m.streamRaw
	if content != "" {
		m.history = append(m.history, ollama.Message{Role: "assistant", Content: content})
		rendered, err := m.renderer.Render(content)
		if err != nil {
			rendered = content
		}
		toks := evalCount
		approx := false
		if toks <= 0 {
			toks = estimateTokens(content)
			approx = true
		}
		m.transcript += m.roleHeader("Assistant", asstStyle, toks, approx) + rendered + "\n\n"
	}
	m.streamRaw = ""
	m.streaming = false
}

func (m *Model) roleHeader(label string, style lipgloss.Style, tokens int, approx bool) string {
	line := style.Render(label)
	if tokens > 0 {
		suffix := fmt.Sprintf(" · %d tok", tokens)
		if approx {
			suffix = fmt.Sprintf(" · ~%d tok", tokens)
		}
		line += statusStyle.Render(suffix)
	}
	return line + "\n" + m.horizontalRule() + "\n"
}

func (m *Model) horizontalRule() string {
	w := m.width
	if w <= 0 {
		w = m.viewport.Width
	}
	if w < 8 {
		w = 40
	}
	return ruleStyle.Render(strings.Repeat("─", w))
}

// estimateTokens is a rough char-based estimate when Ollama has not reported counts yet.
func estimateTokens(s string) int {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

func (m *Model) refreshViewport(force bool) {
	var body strings.Builder
	body.WriteString(m.transcript)
	if m.streaming || m.streamRaw != "" {
		toks := estimateTokens(m.streamRaw)
		body.WriteString(m.roleHeader("Assistant", asstStyle, toks, true))
		if m.streamRaw == "" {
			body.WriteString(statusStyle.Render("…"))
		} else {
			var rendered string
			var err error
			if force {
				rendered, err = m.renderer.Render(m.streamRaw)
			} else {
				var ok bool
				rendered, ok, err = m.renderer.RenderThrottled(m.streamRaw)
				if !ok && err == nil {
					if m.viewport.TotalLineCount() == 0 {
						rendered, err = m.renderer.Render(m.streamRaw)
					} else {
						return
					}
				}
			}
			if err != nil {
				body.WriteString(m.streamRaw)
			} else {
				body.WriteString(rendered)
			}
		}
	}
	m.viewport.SetContent(body.String())
	m.viewport.GotoBottom()
}

// ApplyToken is used by tests to simulate a stream token without the TUI loop.
func (m *Model) ApplyToken(content string) {
	m.streaming = true
	m.streamPhase = phaseGenerating
	if m.streamStart.IsZero() {
		m.streamStart = time.Now()
	}
	m.streamRaw += content
	m.approxTokens += utf8.RuneCountInString(content)
}

// ApplyDone is used by tests to finalize a stream.
func (m *Model) ApplyDone() {
	m.finalizeStream(0)
	m.streaming = false
	m.streamPhase = phaseIdle
}

// ApplyCancel is used by tests to clear streaming state after cancel.
func (m *Model) ApplyCancel() {
	if m.streamRaw != "" {
		m.finalizeStream(0)
	}
	m.streaming = false
	m.streamPhase = phaseIdle
	m.streamRaw = ""
	m.streamCancel = nil
	m.approxTokens = 0
}

// Streaming reports whether a generation is in flight.
func (m *Model) Streaming() bool { return m.streaming }

// StreamRaw returns the in-progress assistant markdown.
func (m *Model) StreamRaw() string { return m.streamRaw }

// ApproxTokens returns the live approximate token count.
func (m *Model) ApproxTokens() int { return m.approxTokens }

// LastToksPerSec returns the most recent tokens/s reading.
func (m *Model) LastToksPerSec() float64 { return m.lastToksPerSec }

// History returns a copy of the chat history.
func (m *Model) History() []ollama.Message {
	out := make([]ollama.Message, len(m.history))
	copy(out, m.history)
	return out
}

// Transcript returns the frozen rendered transcript.
func (m *Model) Transcript() string { return m.transcript }

// Status returns the current status line text.
func (m *Model) Status() string { return m.status }

// Notice returns the ephemeral command-feedback line.
func (m *Model) Notice() string { return m.notice }

func (m *Model) setNotice(s string) {
	m.notice = s
	if m.ready && m.height > 0 {
		m.layoutViewport()
	}
}

func (m *Model) clearNotice() {
	if m.notice == "" {
		return
	}
	m.notice = ""
	if m.ready && m.height > 0 {
		m.layoutViewport()
	}
}

// CtxUsed returns last reported context tokens used.
func (m *Model) CtxUsed() int { return m.ctxUsed }

// CtxMax returns the effective context window size.
func (m *Model) CtxMax() int { return m.ctxMax }

// Multiline reports whether """ multiline input mode is active.
func (m *Model) Multiline() bool { return m.multiline }

