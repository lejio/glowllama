// Package ui is the Bubble Tea chat TUI for glowllama.
//
// Assistant replies stream as markdown and are live-rendered with Glamour
// (throttled so large models do not burn CPU on every token). Slash commands
// registered here are never forwarded as user prompts — including unknown
// /foo. The program does not enable WithMouseCellMotion, so native terminal
// text selection still works; bracketed paste stays on (Bubble Tea default).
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

	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/ollama"
	"github.com/geneni/glowllama/render"
)

// streamEvent is one unit from the Ollama stream goroutine onto the Tea loop.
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
//
// Phases drive the spinner line only: loading (weights not yet resident),
// thinking (stream open / thinking deltas), generating (content tokens).
type streamPhase int

const (
	phaseIdle streamPhase = iota
	phaseLoading
	phaseThinking
	phaseGenerating
)

// Config holds startup options for the chat TUI.
type Config struct {
	Model         string
	Style         string
	Width         int
	Host          string
	Client        Backend
	ExtraCommands []Command // optional commands merged at New (extensions)

	// Display comes from config.yaml ui:. Nil means built-in defaults
	// (all show_* true, labels You/Assistant).
	Display *DisplayConfig

	// SessionSeed comes from config.yaml session:. Nil means built-in
	// session defaults (verbose/word_wrap/keep_history true).
	SessionSeed *SessionSeed
}

// DisplayConfig controls TUI chrome text and visibility (not theme colors).
type DisplayConfig struct {
	ShowTokens       bool
	ShowContext      bool
	ShowWelcome      bool
	ShowRules        bool
	UserLabel        string
	AssistantLabel   string
	InputPlaceholder string // empty → built-in placeholder
}

// SessionSeed initializes the interactive session from config.yaml.
type SessionSeed struct {
	System      string
	Options     map[string]any
	Format      string
	Verbose     bool
	WordWrap    bool
	KeepHistory bool
	Think       *bool
	ThinkLevel  string
}

// Model is the Bubble Tea chat application: transcript viewport, slash-aware
// input, and a throttled Glamour stream of assistant markdown.
type Model struct {
	cfg      Config
	client   Backend
	renderer *render.Markdown
	registry *commandRegistry
	styles   uiStyles

	viewport viewport.Model
	textarea textarea.Model
	spinner  spinner.Model

	history []ollama.Message
	session session

	// Frozen rendered transcript (completed turns).
	transcript string

	// In-flight assistant raw markdown + stream control.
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

	multiline bool // """ … """ Ollama-compatible multiline prompt mode

	// Submitted prompt/command recall (← older, → newer).
	inputHist []string
	histIdx   int // -1 = editing live draft
	histDraft string

	suggestions  []suggestion
	suggestIdx   int
	suggestDraft string   // typed prefix while ↑/↓ browsing
	suggestNav   bool     // true while cycling suggestions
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

// New creates the chat UI model. Client defaults to an Ollama HTTP client on Host.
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
	placeholder := "Ask anything… (/help for commands)"
	if cfg.Display != nil && strings.TrimSpace(cfg.Display.InputPlaceholder) != "" {
		placeholder = cfg.Display.InputPlaceholder
	}
	ta.Placeholder = placeholder
	ta.Focus()
	ta.Prompt = "❯ "
	ta.CharLimit = 0
	ta.SetHeight(1)
	ta.ShowLineNumbers = false
	// Enter is owned by handleEnter (send / multiline / suggestions); Ctrl+J
	// inserts a newline. Bubbles' default InsertNewline would race with that.
	ta.KeyMap.InsertNewline.SetEnabled(false)
	ta.MaxWidth = 0 // no cap; follow terminal width
	styles := stylesForTheme(cfg.Style)
	applyTextareaStyles(&ta, styles, width)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styles.spinner

	sess := sessionFromSeed(cfg.SessionSeed)
	m := &Model{
		cfg:      cfg,
		client:   client,
		renderer: renderer,
		registry: newCommandRegistry(cfg.ExtraCommands),
		styles:   styles,
		textarea: ta,
		spinner:  sp,
		session:  sess,
		histIdx:  -1,
	}
	if sess.System != "" {
		m.history = []ollama.Message{{Role: "system", Content: sess.System}}
	}
	if n := numCtxFromOptions(sess.Options); n > 0 {
		m.ctxMax = n
	}
	m.fetchAndRefreshContextMax()
	m.refreshLocalModels()
	m.refreshModelLoaded()
	m.status = m.readyStatus()
	return m, nil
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

// Init starts the cursor blink and spinner tick.
func (m Model) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, m.spinner.Tick)
}

// Update handles window size, keys, stream events, and Bubbles child updates.
//
// While streaming, textarea input is frozen so the user cannot edit mid-reply;
// Ctrl+C cancels the request. Stream tokens refresh the viewport throttled;
// done/cancel/error force a final Glamour pass.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.refreshSuggestions()
		m.layoutViewport()
		m.textarea.SetWidth(msg.Width)
		applyTextareaStyles(&m.textarea, m.styles, msg.Width)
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
				// Push a drill frame only when accepting opens another page
				// (e.g. /show → topics) so Esc can restore the prior input.
				if len(slashSuggestions(m.registry, next, m.localModels)) > 0 {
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
			// ←/→ recall submitted prompts only when not suggesting; while the
			// suggestion list is open, swallow arrows so they do not move the
			// caret inside a prefilled completion.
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
		// Keep any tokens already received as a partial assistant turn.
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
			// Typing exits ↑/↓ browse mode so the list refilters from the draft.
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

// View renders the header (title, model, context meter), transcript, input,
// suggestion list, and status/error lines.
func (m Model) View() string {
	if !m.ready {
		return "\n  Initializing…"
	}
	var b strings.Builder
	b.WriteString(m.styles.title.Render("glowllama") + "  " + m.styles.status.Render(m.cfg.Model))
	if m.showContext() {
		if meter := m.contextMeterView(); meter != "" {
			b.WriteString("  " + meter)
		}
	}
	b.WriteString("\n")
	b.WriteString(m.viewport.View())
	b.WriteString("\n")
	if m.showErr != "" {
		b.WriteString(m.styles.err.Render("error: "+m.showErr) + "\n")
	}
	b.WriteString(padInputLine(m.textarea.View(), m.width, m.styles.inputBG))
	if sug := m.suggestionsView(); sug != "" {
		b.WriteString("\n")
		b.WriteString(sug)
	}
	if m.notice != "" {
		b.WriteString("\n")
		b.WriteString(m.styles.status.Render(m.notice))
	}
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(m.styles.status.Render(m.status))
	}
	return b.String()
}

func (m Model) welcome() string {
	if !m.showWelcome() {
		return ""
	}
	return m.styles.help.Render(fmt.Sprintf(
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

// startPrompt appends the user turn and launches the Ollama chat stream.
func (m *Model) startPrompt(prompt string) (tea.Model, tea.Cmd) {
	m.clearNotice()
	m.showErr = ""
	m.multiline = false
	m.textarea.Reset()
	m.syncTextareaHeight()
	m.history = append(m.history, ollama.Message{Role: "user", Content: prompt})

	userBlock := m.roleHeader(m.userLabel(), m.styles.user, estimateTokens(prompt), true) + prompt + "\n\n"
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

// handleEnter sends the prompt, toggles """ multiline mode, or drills
// slash suggestions. Enter never inserts a newline outside multiline mode
// (use Ctrl+J for that).
func (m *Model) handleEnter() (tea.Model, tea.Cmd) {
	if !m.multiline && m.acceptSuggestionOnEnter() {
		return *m, nil
	}

	raw := m.textarea.Value()
	m.clearSuggestions()

	if m.multiline {
		// Closing """ on its own (or at end of line) ends the block and sends.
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
		// Still collecting: Enter is a newline, matching Ollama REPL UX.
		m.textarea.InsertString("\n")
		m.syncTextareaHeight()
		m.status = `multiline · """ to end`
		return *m, nil
	}

	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, `"""`) {
		rest := strings.TrimPrefix(trimmed, `"""`)
		// Same-line """body""" is a one-shot multiline without entering the mode.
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
	more := slashSuggestions(m.registry, next, m.localModels)

	if len(more) > 0 {
		cmd := suggestionCommand(next)
		// Drill when the user is cycling, or the command requires args.
		// Optional-arg commands (e.g. /help) still run on Enter if not navigating.
		if m.suggestNav || m.registry.requiresArgs(cmd) {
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

// dispatchPrompt routes leading "/" through handleSlash (never as a chat
// prompt) and otherwise starts a generation.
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
	// Footer must reserve every line View draws below the viewport so the
	// transcript never collides with input, suggestions, notice, or status.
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
	m.suggestions = slashSuggestions(m.registry, m.textarea.Value(), m.localModels)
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
	if len(slashSuggestions(m.registry, parent, m.localModels)) == 0 {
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
			b.WriteString(m.styles.suggestActive.Render("› "+line))
		} else {
			b.WriteString(m.styles.suggest.Render("  "+line))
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
	cat, ok := chat.AsCatalog(m.client)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tags, err := cat.List(ctx)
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

// messagesForChat builds the request message list. With KeepHistory off, only
// the system message (if any) and the latest user turn are sent.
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

// runStream bridges client.StreamChat onto the events channel for waitStreamEvent.
func runStream(ctx context.Context, client Backend, model string, msgs []ollama.Message, opts ollama.ChatOptions, ch chan<- streamEvent) {
	defer close(ch)
	err := client.StreamChat(ctx, ollama.ChatRequest{Model: model, Messages: msgs, Options: opts}, func(chunk ollama.Chunk) error {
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

// waitStreamEvent returns a Tea command that blocks until the next streamEvent.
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

// finalizeStream commits the in-flight assistant markdown into history and the
// frozen transcript (Glamour render).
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
		m.transcript += m.roleHeader(m.assistantLabel(), m.styles.assistant, toks, approx) + rendered + "\n\n"
	}
	m.streamRaw = ""
	m.streaming = false
}

func (m *Model) roleHeader(label string, style lipgloss.Style, tokens int, approx bool) string {
	line := style.Render(label)
	if m.showTokens() && tokens > 0 {
		suffix := fmt.Sprintf(" · %d tok", tokens)
		if approx {
			suffix = fmt.Sprintf(" · ~%d tok", tokens)
		}
		line += m.styles.status.Render(suffix)
	}
	out := line + "\n"
	if m.showRules() {
		out += m.horizontalRule() + "\n"
	}
	return out
}

func (m *Model) horizontalRule() string {
	w := m.width
	if w <= 0 {
		w = m.viewport.Width
	}
	if w < 8 {
		w = 40
	}
	return m.styles.rule.Render(strings.Repeat("─", w))
}

// estimateTokens is a rough char-based estimate when Ollama has not reported counts yet.
func estimateTokens(s string) int {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

// refreshViewport rebuilds the transcript + live assistant pane.
//
// force=true always re-renders with Glamour (resize, turn complete). force=false
// uses RenderThrottled so token floods do not re-parse markdown every tick;
// if the throttle skips and the viewport is still empty, fall through to a
// full render so the first paint is not blank.
func (m *Model) refreshViewport(force bool) {
	var body strings.Builder
	body.WriteString(m.transcript)
	if m.streaming || m.streamRaw != "" {
		toks := estimateTokens(m.streamRaw)
		body.WriteString(m.roleHeader(m.assistantLabel(), m.styles.assistant, toks, true))
		if m.streamRaw == "" {
			body.WriteString(m.styles.status.Render("…"))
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

func (m Model) showTokens() bool {
	if m.cfg.Display == nil {
		return true
	}
	return m.cfg.Display.ShowTokens
}

func (m Model) showContext() bool {
	if m.cfg.Display == nil {
		return true
	}
	return m.cfg.Display.ShowContext
}

func (m Model) showWelcome() bool {
	if m.cfg.Display == nil {
		return true
	}
	return m.cfg.Display.ShowWelcome
}

func (m Model) showRules() bool {
	if m.cfg.Display == nil {
		return true
	}
	return m.cfg.Display.ShowRules
}

func (m Model) userLabel() string {
	if m.cfg.Display != nil && m.cfg.Display.UserLabel != "" {
		return m.cfg.Display.UserLabel
	}
	return "You"
}

func (m Model) assistantLabel() string {
	if m.cfg.Display != nil && m.cfg.Display.AssistantLabel != "" {
		return m.cfg.Display.AssistantLabel
	}
	return "Assistant"
}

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

