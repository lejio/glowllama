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
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	userStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	asstStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	helpStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
)

// streamEvent is one unit from the Ollama stream goroutine.
type streamEvent struct {
	token        string
	done         bool
	err          error
	evalCount    int
	evalDuration int64
	tokensPerSec float64
}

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
	streamRaw    string
	streamCancel context.CancelFunc
	events       <-chan streamEvent

	streamStart   time.Time
	approxTokens  int
	lastToksPerSec float64

	width   int
	height  int
	ready   bool
	status  string
	showErr string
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
	ta.Placeholder = "Ask anything… (/? help · /c copy · Esc quit)"
	ta.Focus()
	ta.Prompt = "❯ "
	ta.CharLimit = 0
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	ta.KeyMap.InsertNewline.SetEnabled(false)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("212"))

	return &Model{
		cfg:      cfg,
		client:   client,
		renderer: renderer,
		textarea: ta,
		spinner:  sp,
		session:  newSession(),
		status:   fmt.Sprintf("model %s · ready", cfg.Model),
	}, nil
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
		headerHeight := 2
		footerHeight := 6
		viewportHeight := msg.Height - headerHeight - footerHeight
		if viewportHeight < 3 {
			viewportHeight = 3
		}
		if !m.ready {
			m.viewport = viewport.New(msg.Width, viewportHeight)
			m.viewport.SetContent(m.welcome())
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = viewportHeight
		}
		m.textarea.SetWidth(msg.Width - 2)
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
		case tea.KeyEsc, tea.KeyCtrlD:
			if !m.streaming {
				return m, tea.Quit
			}
		case tea.KeyCtrlJ:
			m.textarea.InsertString("\n")
			return m, nil
		case tea.KeyEnter:
			if m.streaming {
				return m, nil
			}
			prompt := strings.TrimSpace(m.textarea.Value())
			if prompt == "" {
				return m, nil
			}
			if strings.HasPrefix(prompt, "/") {
				handled, quit := m.handleSlash(prompt)
				if quit {
					return m, tea.Quit
				}
				if handled {
					return m, nil
				}
			}
			return m.startPrompt(prompt)
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.streaming {
			m.status = m.streamingStatus()
			cmds = append(cmds, cmd)
		}

	case streamTokenMsg:
		m.streamRaw += msg.Content
		m.approxTokens += utf8.RuneCountInString(msg.Content)
		m.status = m.streamingStatus()
		m.refreshViewport(false)
		cmds = append(cmds, waitStreamEvent(m.events), m.spinner.Tick)

	case streamDoneMsg:
		m.finalizeStream()
		m.streaming = false
		m.streamCancel = nil
		m.events = nil
		if msg.TokensPerSec > 0 {
			m.lastToksPerSec = msg.TokensPerSec
		}
		m.status = m.readyStatus()
		m.approxTokens = 0
		m.refreshViewport(true)

	case streamCancelMsg:
		if m.streamRaw != "" {
			m.finalizeStream()
		}
		m.streaming = false
		m.streamRaw = ""
		m.streamCancel = nil
		m.events = nil
		m.approxTokens = 0
		m.status = "canceled · ready"
		m.refreshViewport(true)

	case streamErrMsg:
		m.streaming = false
		m.streamCancel = nil
		m.events = nil
		m.approxTokens = 0
		m.showErr = msg.Err.Error()
		if m.streamRaw != "" {
			m.finalizeStream()
		} else {
			m.streamRaw = ""
		}
		m.status = "error · ready"
		m.refreshViewport(true)
	}

	if !m.streaming {
		var cmd tea.Cmd
		m.textarea, cmd = m.textarea.Update(msg)
		cmds = append(cmds, cmd)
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
	b.WriteString("\n")
	b.WriteString(m.viewport.View())
	b.WriteString("\n")
	if m.showErr != "" {
		b.WriteString(errStyle.Render("error: "+m.showErr) + "\n")
	}
	b.WriteString(m.textarea.View())
	b.WriteString("\n")
	b.WriteString(helpStyle.Render("enter send · /? help · /c copy · /y [n] code · pgup/pgdn · esc quit"))
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(statusStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) welcome() string {
	return helpStyle.Render(fmt.Sprintf(
		"Connected to Ollama · chatting with %s\nMarkdown streams live via Glamour (Glow's renderer).\nType /? for commands · /c copies last reply · /y [n] copies a code block.\n",
		m.cfg.Model,
	))
}

func (m *Model) streamingStatus() string {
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
}

func (m *Model) startPrompt(prompt string) (tea.Model, tea.Cmd) {
	m.showErr = ""
	m.textarea.Reset()
	m.history = append(m.history, ollama.Message{Role: "user", Content: prompt})

	userBlock := userStyle.Render("You") + "\n" + prompt + "\n\n"
	m.transcript += userBlock

	m.streaming = true
	m.streamRaw = ""
	m.approxTokens = 0
	m.streamStart = time.Now()
	m.status = m.spinner.View() + " thinking…"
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

	return m, tea.Batch(m.spinner.Tick, waitStreamEvent(ch))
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
				m.status = "copy failed"
				return
			}
			m.status = "copied last reply"
			return
		}
	}
	m.status = "nothing to copy"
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
			m.status = fmt.Sprintf("no code block %d (have %d)", chosen, len(fences))
			return
		}
		if err := clipboard.WriteAll(fences[chosen-1].Code); err != nil {
			m.showErr = "clipboard: " + err.Error()
			m.status = "copy failed"
			return
		}
		m.status = fmt.Sprintf("copied code block (%d/%d)", chosen, len(fences))
		return
	}
	m.status = "no code block to copy"
}

func runStream(ctx context.Context, client *ollama.Client, model string, msgs []ollama.Message, opts ollama.ChatOptions, ch chan<- streamEvent) {
	defer close(ch)
	err := client.StreamChat(ctx, model, msgs, opts, func(chunk ollama.Chunk) error {
		if chunk.Message.Content != "" {
			select {
			case ch <- streamEvent{token: chunk.Message.Content}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if chunk.Done {
			select {
			case ch <- streamEvent{
				done:         true,
				evalCount:    chunk.EvalCount,
				evalDuration: chunk.EvalDuration,
				tokensPerSec: chunk.TokensPerSecond(),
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
				EvalCount:    ev.evalCount,
				EvalDuration: ev.evalDuration,
				TokensPerSec: ev.tokensPerSec,
			}
		}
		return streamTokenMsg{Content: ev.token}
	}
}

func (m *Model) cancelStream() {
	if m.streamCancel != nil {
		m.streamCancel()
	}
}

func (m *Model) finalizeStream() {
	content := m.streamRaw
	if content != "" {
		m.history = append(m.history, ollama.Message{Role: "assistant", Content: content})
		rendered, err := m.renderer.Render(content)
		if err != nil {
			rendered = content
		}
		m.transcript += asstStyle.Render("Assistant") + "\n" + rendered + "\n\n"
	}
	m.streamRaw = ""
	m.streaming = false
}

func (m *Model) refreshViewport(force bool) {
	var body strings.Builder
	body.WriteString(m.transcript)
	if m.streaming || m.streamRaw != "" {
		body.WriteString(asstStyle.Render("Assistant") + "\n")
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
	if m.streamStart.IsZero() {
		m.streamStart = time.Now()
	}
	m.streamRaw += content
	m.approxTokens += utf8.RuneCountInString(content)
}

// ApplyDone is used by tests to finalize a stream.
func (m *Model) ApplyDone() {
	m.finalizeStream()
}

// ApplyCancel is used by tests to clear streaming state after cancel.
func (m *Model) ApplyCancel() {
	if m.streamRaw != "" {
		m.finalizeStream()
	}
	m.streaming = false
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
