package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultHost = "http://localhost:11434"

// Message is a single chat turn in the Ollama /api/chat format.
type Message struct {
	Role     string `json:"role"`
	Content  string `json:"content"`
	Thinking string `json:"thinking,omitempty"`
}

// Chunk is one NDJSON object from a streaming /api/chat response.
type Chunk struct {
	Model   string  `json:"model"`
	Message Message `json:"message"`
	Done    bool    `json:"done"`
	Error   string  `json:"error,omitempty"`

	PromptEvalCount int   `json:"prompt_eval_count,omitempty"`
	EvalCount       int   `json:"eval_count,omitempty"`
	EvalDuration    int64 `json:"eval_duration,omitempty"`
}

// TokensPerSecond returns Ollama's reported generation rate, or 0 if unavailable.
func (c Chunk) TokensPerSecond() float64 {
	if c.EvalCount <= 0 || c.EvalDuration <= 0 {
		return 0
	}
	secs := float64(c.EvalDuration) / 1e9
	if secs <= 0 {
		return 0
	}
	return float64(c.EvalCount) / secs
}

// ChatOptions are optional fields for /api/chat.
type ChatOptions struct {
	Options map[string]any
	Format  string // "" or "json"
	Think   any    // bool or string level; nil omitted
}

// ShowResponse is a subset of /api/show used by slash commands.
type ShowResponse struct {
	License    string         `json:"license"`
	Modelfile  string         `json:"modelfile"`
	Parameters string         `json:"parameters"`
	Template   string         `json:"template"`
	System     string         `json:"system"`
	Details    map[string]any `json:"details"`
	ModelInfo  map[string]any `json:"model_info"`
}

// Client talks to a local Ollama HTTP API.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient builds a client. host may be empty (defaults to Ollama local).
func NewClient(host string) *Client {
	if host == "" {
		host = defaultHost
	}
	host = strings.TrimRight(host, "/")
	return &Client{
		BaseURL: host,
		HTTPClient: &http.Client{
			Timeout: 0,
		},
	}
}

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []Message      `json:"messages"`
	Stream   bool           `json:"stream"`
	Options  map[string]any `json:"options,omitempty"`
	Format   string         `json:"format,omitempty"`
	Think    any            `json:"think,omitempty"`
}

// StreamChat posts to /api/chat with stream=true and invokes onChunk for each NDJSON line.
func (c *Client) StreamChat(ctx context.Context, model string, messages []Message, opts ChatOptions, onChunk func(Chunk) error) error {
	if model == "" {
		return fmt.Errorf("model is required")
	}
	reqBody := chatRequest{
		Model:    model,
		Messages: messages,
		Stream:   true,
		Options:  opts.Options,
		Format:   opts.Format,
		Think:    opts.Think,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("chat request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama returned %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var chunk Chunk
		if err := json.Unmarshal(line, &chunk); err != nil {
			return fmt.Errorf("decode chunk: %w", err)
		}
		if chunk.Error != "" {
			return fmt.Errorf("ollama: %s", chunk.Error)
		}
		if err := onChunk(chunk); err != nil {
			return err
		}
		if chunk.Done {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("read stream: %w", err)
	}
	return nil
}

// Show fetches model metadata via POST /api/show.
func (c *Client) Show(ctx context.Context, model string) (*ShowResponse, error) {
	if model == "" {
		return nil, fmt.Errorf("model is required")
	}
	body, err := json.Marshal(map[string]string{"model": model})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/show", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("show request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama returned %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var out ShowResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("decode show: %w", err)
	}
	return &out, nil
}

// CreateModel creates a derived model via POST /api/create (Ollama /save semantics).
func (c *Client) CreateModel(ctx context.Context, name, from, system string, messages []Message) error {
	if name == "" || from == "" {
		return fmt.Errorf("model name and from are required")
	}
	payload := map[string]any{
		"model":  name,
		"from":   from,
		"stream": false,
	}
	if system != "" {
		payload["system"] = system
	}
	if len(messages) > 0 {
		payload["messages"] = messages
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/create", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama returned %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return nil
}

// Ping checks that the Ollama server is reachable.
func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/tags", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach ollama at %s: %w", c.BaseURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama at %s returned %s", c.BaseURL, resp.Status)
	}
	return nil
}

// ModelTag is one entry from GET /api/tags.
type ModelTag struct {
	Name       string `json:"name"`
	Model      string `json:"model"`
	Size       int64  `json:"size"`
	Digest     string `json:"digest"`
	ModifiedAt string `json:"modified_at"`
}

// List returns local models via GET /api/tags.
func (c *Client) List(ctx context.Context) ([]ModelTag, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tags request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama returned %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var out struct {
		Models []ModelTag `json:"models"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("decode tags: %w", err)
	}
	return out.Models, nil
}

// RunningModel is one entry from GET /api/ps.
type RunningModel struct {
	Name      string `json:"name"`
	Model     string `json:"model"`
	Size      int64  `json:"size"`
	SizeVRAM  int64  `json:"size_vram"`
	ExpiresAt string `json:"expires_at"`
}

// ListRunning returns loaded models via GET /api/ps.
func (c *Client) ListRunning(ctx context.Context) ([]RunningModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/ps", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ps request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama returned %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var out struct {
		Models []RunningModel `json:"models"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("decode ps: %w", err)
	}
	return out.Models, nil
}

// HasModel reports whether name is present in local tags (exact or with :latest implied).
func (c *Client) HasModel(ctx context.Context, name string) (bool, error) {
	tags, err := c.List(ctx)
	if err != nil {
		return false, err
	}
	return ModelNameKnown(name, tags), nil
}

// IsRunning reports whether name is currently loaded (GET /api/ps).
func (c *Client) IsRunning(ctx context.Context, name string) (bool, error) {
	running, err := c.ListRunning(ctx)
	if err != nil {
		return false, err
	}
	return ModelRunningKnown(name, running), nil
}

// ModelNameKnown checks whether name matches a listed tag.
func ModelNameKnown(name string, tags []ModelTag) bool {
	if name == "" {
		return false
	}
	for _, t := range tags {
		if modelNamesMatch(name, t.Name, t.Model) {
			return true
		}
	}
	return false
}

// ModelRunningKnown checks whether name matches a loaded model from /api/ps.
func ModelRunningKnown(name string, running []RunningModel) bool {
	if name == "" {
		return false
	}
	for _, r := range running {
		if modelNamesMatch(name, r.Name, r.Model) {
			return true
		}
	}
	return false
}

func modelNamesMatch(want, name, model string) bool {
	if name == want || model == want {
		return true
	}
	// "llama3" matches "llama3:latest"
	if !strings.Contains(want, ":") {
		if name == want+":latest" || strings.HasPrefix(name, want+":") {
			return true
		}
	}
	return false
}

// ParseOptionValue converts a parameter string to a JSON-friendly value.
func ParseOptionValue(s string) any {
	if s == "true" {
		return true
	}
	if s == "false" {
		return false
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}
