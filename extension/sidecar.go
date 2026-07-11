package extension

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sync"

	"github.com/geneni/glowllama/chat"
)

// Host→plugin request (one JSON object per line on stdin).
// Ops: ping (round-trip OK), chat (stream chunk/done), tool (stream text/done).
type sidecarRequest struct {
	Op       string         `json:"op"`
	Model    string         `json:"model,omitempty"`
	Messages []chat.Message `json:"messages,omitempty"`
	Name     string         `json:"name,omitempty"`  // tool
	Input    string         `json:"input,omitempty"` // tool
}

// Plugin→host response / events (one JSON object per stdout line).
type sidecarEvent struct {
	OK      bool   `json:"ok,omitempty"`
	Error   string `json:"error,omitempty"`
	Event   string `json:"event,omitempty"` // chunk|text|done
	Content string `json:"content,omitempty"`
}

// ToolEvent is a streamed unit from op=tool (mirrors agent.Event shape).
type ToolEvent struct {
	Type    string // "text", "done", "error"
	Content string
}

// SidecarProcess runs a hashed extension binary over stdio NDJSON.
// Every start re-verifies sha256 so a swapped binary cannot run under a
// previously trusted digest.
type SidecarProcess struct {
	path   string
	sha256 string
}

// NewSidecarProcess wraps path; sha256 must match before each start.
func NewSidecarProcess(path, sha256 string) *SidecarProcess {
	return &SidecarProcess{path: path, sha256: sha256}
}

func (s *SidecarProcess) verify() error {
	return VerifyFileSHA256(s.path, s.sha256)
}

// Tool invokes op=tool and streams text/done events until done or error.
// The process is short-lived: one request per exec (no persistent daemon).
func (s *SidecarProcess) Tool(ctx context.Context, name, input string, onEvent func(ToolEvent) error) error {
	if err := s.verify(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, s.path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start sidecar: %w", err)
	}
	defer func() { _ = cmd.Wait() }()

	if err := json.NewEncoder(stdin).Encode(sidecarRequest{
		Op:    "tool",
		Name:  name,
		Input: input,
	}); err != nil {
		_ = stdin.Close()
		return err
	}
	_ = stdin.Close()

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		var ev sidecarEvent
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return fmt.Errorf("sidecar decode: %w", err)
		}
		if ev.Error != "" {
			return fmt.Errorf("sidecar: %s", ev.Error)
		}
		switch ev.Event {
		case "text", "chunk":
			if err := onEvent(ToolEvent{Type: "text", Content: ev.Content}); err != nil {
				return err
			}
		case "done":
			return onEvent(ToolEvent{Type: "done"})
		default:
			if ev.OK {
				continue
			}
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return fmt.Errorf("sidecar: tool stream ended without done")
}

// SidecarProvider talks to an extension binary over stdio NDJSON as chat.Provider.
// It is registered only when allow_sidecars is on and the digest matches.
type SidecarProvider struct {
	id string
	*SidecarProcess
}

// NewSidecarProvider wraps a sidecar executable as chat.Provider.
// sha256 must match the file on disk before each process start.
func NewSidecarProvider(id, path, sha256 string) *SidecarProvider {
	return &SidecarProvider{
		id:             id,
		SidecarProcess: NewSidecarProcess(path, sha256),
	}
}

// ID implements chat.Provider. Empty id falls back to "sidecar".
func (s *SidecarProvider) ID() string {
	if s.id != "" {
		return s.id
	}
	return "sidecar"
}

// Ping implements chat.Provider via a one-shot op=ping round trip.
func (s *SidecarProvider) Ping(ctx context.Context) error {
	var resp sidecarEvent
	if err := s.roundTrip(ctx, sidecarRequest{Op: "ping"}, &resp); err != nil {
		return err
	}
	if resp.Error != "" {
		return fmt.Errorf("sidecar: %s", resp.Error)
	}
	if !resp.OK {
		return fmt.Errorf("sidecar ping failed")
	}
	return nil
}

// StreamChat implements chat.Provider: writes op=chat, then maps plugin
// chunk/done events onto chat.Chunk until Done or error.
func (s *SidecarProvider) StreamChat(ctx context.Context, req chat.ChatRequest, onChunk func(chat.Chunk) error) error {
	if err := s.verify(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, s.path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start sidecar: %w", err)
	}
	defer func() { _ = cmd.Wait() }()

	enc := json.NewEncoder(stdin)
	if err := enc.Encode(sidecarRequest{
		Op:       "chat",
		Model:    req.Model,
		Messages: req.Messages,
	}); err != nil {
		_ = stdin.Close()
		return err
	}
	_ = stdin.Close()

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		var ev sidecarEvent
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return fmt.Errorf("sidecar decode: %w", err)
		}
		if ev.Error != "" {
			return fmt.Errorf("sidecar: %s", ev.Error)
		}
		switch ev.Event {
		case "chunk":
			if err := onChunk(chat.Chunk{
				Message: chat.Message{Role: "assistant", Content: ev.Content},
			}); err != nil {
				return err
			}
		case "done":
			return onChunk(chat.Chunk{
				Message: chat.Message{Role: "assistant"},
				Done:    true,
			})
		default:
			if ev.OK {
				continue
			}
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return fmt.Errorf("sidecar: stream ended without done")
}

// roundTrip starts the sidecar, writes one request line, reads the first
// response line, then waits for exit. Used for ping (non-streaming ops).
func (s *SidecarProcess) roundTrip(ctx context.Context, req sidecarRequest, resp *sidecarEvent) error {
	if err := s.verify(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, s.path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start sidecar: %w", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = cmd.Wait()
	}()

	if err := json.NewEncoder(stdin).Encode(req); err != nil {
		_ = stdin.Close()
		wg.Wait()
		return err
	}
	_ = stdin.Close()

	data, err := io.ReadAll(stdout)
	wg.Wait()
	if err != nil {
		return err
	}
	line := data
	if i := indexByte(data, '\n'); i >= 0 {
		line = data[:i]
	}
	if len(line) == 0 {
		return fmt.Errorf("sidecar: empty response")
	}
	return json.Unmarshal(line, resp)
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

var _ chat.Provider = (*SidecarProvider)(nil)
