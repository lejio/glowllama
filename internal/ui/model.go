package ui

import (
	"context"
	"fmt"
	"strings"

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
	token string
	done  bool
	err   error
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

	// Frozen rendered transcript (completed turns).
	transcript string

	// In-flight assistant raw markdown.
	streaming    bool
	streamRaw    string
	streamCancel context.CancelFunc
	events       <-chan streamEvent

	width  int
	height int
	ready  bool
	status string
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
	ta.Placeholder = "Ask anything… (Enter send, Ctrl+J newline, Ctrl+C cancel, Esc quit)"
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
		wrap := msg.Width - 4
		if m.cfg.Width > 0 && m.cfg.Width < wrap {
			wrap = m.cfg.Width
		}
		_ = m.renderer.SetWidth(m.cfg.Style, wrap)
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
			if prompt == "/bye" || prompt == "/exit" || prompt == "/quit" {
				return m, tea.Quit
			}
			return m.startPrompt(prompt)
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.streaming {
			m.status = m.spinner.View() + " generating…"
			cmds = append(cmds, cmd)
		}

	case streamTokenMsg:
		m.streamRaw += msg.Content
		m.status = m.spinner.View() + " generating…"
		m.refreshViewport(false)
		cmds = append(cmds, waitStreamEvent(m.events), m.spinner.Tick)

	case streamDoneMsg:
		m.finalizeStream()
		m.streaming = false
		m.streamCancel = nil
		m.events = nil
		m.status = fmt.Sprintf("model %s · ready", m.cfg.Model)
		m.refreshViewport(true)

	case streamCancelMsg:
		if m.streamRaw != "" {
			m.finalizeStream()
		}
		m.streaming = false
		m.streamRaw = ""
		m.streamCancel = nil
		m.events = nil
		m.status = "canceled · ready"
		m.refreshViewport(true)

	case streamErrMsg:
		m.streaming = false
		m.streamCancel = nil
		m.events = nil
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
	b.WriteString(helpStyle.Render("enter send · ctrl+j newline · ctrl+c cancel/quit · esc quit"))
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(statusStyle.Render(m.status))
	}
	return b.String()
}

func (m Model) welcome() string {
	return helpStyle.Render(fmt.Sprintf(
		"Connected to Ollama · chatting with %s\nMarkdown streams live via Glamour (Glow's renderer).\n",
		m.cfg.Model,
	))
}

func (m *Model) startPrompt(prompt string) (tea.Model, tea.Cmd) {
	m.showErr = ""
	m.textarea.Reset()
	m.history = append(m.history, ollama.Message{Role: "user", Content: prompt})

	userBlock := userStyle.Render("You") + "\n" + prompt + "\n\n"
	m.transcript += userBlock

	m.streaming = true
	m.streamRaw = ""
	m.status = m.spinner.View() + " thinking…"
	m.refreshViewport(true)

	ctx, cancel := context.WithCancel(context.Background())
	m.streamCancel = cancel

	ch := make(chan streamEvent, 64)
	m.events = ch

	client := m.client
	model := m.cfg.Model
	msgs := append([]ollama.Message(nil), m.history...)

	go runStream(ctx, client, model, msgs, ch)

	return m, tea.Batch(m.spinner.Tick, waitStreamEvent(ch))
}

func runStream(ctx context.Context, client *ollama.Client, model string, msgs []ollama.Message, ch chan<- streamEvent) {
	defer close(ch)
	err := client.StreamChat(ctx, model, msgs, func(chunk ollama.Chunk) error {
		if chunk.Message.Content != "" {
			select {
			case ch <- streamEvent{token: chunk.Message.Content}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if chunk.Done {
			select {
			case ch <- streamEvent{done: true}:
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
			return streamDoneMsg{}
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
					// Keep previous viewport content; force a soft update via raw on first paint.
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
	m.streamRaw += content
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
}

// Streaming reports whether a generation is in flight.
func (m *Model) Streaming() bool { return m.streaming }

// StreamRaw returns the in-progress assistant markdown.
func (m *Model) StreamRaw() string { return m.streamRaw }

// History returns a copy of the chat history.
func (m *Model) History() []ollama.Message {
	out := make([]ollama.Message, len(m.history))
	copy(out, m.history)
	return out
}

// Transcript returns the frozen rendered transcript.
func (m *Model) Transcript() string { return m.transcript }
