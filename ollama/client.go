// Package ollama implements chat.Provider against Ollama's HTTP API
// (/api/chat, /api/show, /api/create, /api/tags, /api/ps). Prefer OLLAMA_HOST
// for the base URL; never shell out to the ollama CLI from this package.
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

	"github.com/geneni/glowllama/chat"
)

const defaultHost = "http://localhost:11434"
const providerID = "ollama"

// Type aliases keep existing callers compiling against package ollama while
// the canonical types live in package chat.
type (
	Message      = chat.Message
	Chunk        = chat.Chunk
	ChatOptions  = chat.ChatOptions
	ChatRequest  = chat.ChatRequest
	ModelTag     = chat.ModelInfo
	RunningModel = chat.RunningModel
	ShowResponse = chat.ShowInfo
)

// Client talks to a local (or remote) Ollama HTTP API.
// BaseURL has no trailing slash. HTTPClient is shared across calls; Timeout
// must stay 0 so long-lived /api/chat streams are not cut off mid-reply.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient builds a client. Empty host defaults to http://localhost:11434
// (override via OLLAMA_HOST at the CLI layer).
func NewClient(host string) *Client {
	if host == "" {
		host = defaultHost
	}
	host = strings.TrimRight(host, "/")
	return &Client{
		BaseURL: host,
		HTTPClient: &http.Client{
			// Streaming chat can run for minutes; a non-zero Timeout would abort
			// the entire response body once the wall clock expires.
			Timeout: 0,
		},
	}
}

// ID implements chat.Provider.
func (c *Client) ID() string { return providerID }

type chatRequestBody struct {
	Model    string         `json:"model"`
	Messages []Message      `json:"messages"`
	Stream   bool           `json:"stream"`
	Options  map[string]any `json:"options,omitempty"`
	Format   string         `json:"format,omitempty"`
	Think    any            `json:"think,omitempty"`
}

// StreamChat posts to /api/chat with stream=true and invokes onChunk for each NDJSON line.
func (c *Client) StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk) error) error {
	if req.Model == "" {
		return fmt.Errorf("model is required")
	}
	opts := req.Options
	reqBody := chatRequestBody{
		Model:    req.Model,
		Messages: req.Messages,
		Stream:   true,
		Options:  opts.Options,
		Format:   opts.Format,
		Think:    opts.Think,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("chat request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama returned %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	// Ollama streams one JSON object per line (NDJSON), not SSE.
	scanner := bufio.NewScanner(resp.Body)
	// Default scan token size is too small for large thinking/content chunks.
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

// modelNamesMatch mirrors Ollama's informal name matching: exact name/model,
// or an untagged want that matches ":latest" or any "want:…" tag prefix.
// Used by HasModel / IsRunning so "llama3" finds "llama3:latest".
func modelNamesMatch(want, name, model string) bool {
	if name == want || model == want {
		return true
	}
	if !strings.Contains(want, ":") {
		if name == want+":latest" || strings.HasPrefix(name, want+":") {
			return true
		}
	}
	return false
}

// ParseOptionValue converts a /set parameter string into a JSON-friendly value
// (bool, int, float, or leftover string) for Ollama's options map.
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

// Compile-time checks that *Client implements chat capabilities.
var (
	_ chat.Provider       = (*Client)(nil)
	_ chat.ModelCatalog   = (*Client)(nil)
	_ chat.ModelInspector = (*Client)(nil)
	_ chat.RunningModels  = (*Client)(nil)
	_ chat.ModelFactory   = (*Client)(nil)
)
