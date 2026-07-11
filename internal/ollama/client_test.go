package ollama

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamChatConcatenatesContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, _ := w.(http.Flusher)
		lines := []string{
			`{"model":"test","message":{"role":"assistant","content":"Hello"},"done":false}`,
			`{"model":"test","message":{"role":"assistant","content":" world"},"done":false}`,
			`{"model":"test","message":{"role":"assistant","content":"!"},"done":true}`,
		}
		for _, line := range lines {
			_, _ = w.Write([]byte(line + "\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	var got strings.Builder
	var done bool
	err := c.StreamChat(context.Background(), "test", []Message{{Role: "user", Content: "hi"}}, func(chunk Chunk) error {
		got.WriteString(chunk.Message.Content)
		if chunk.Done {
			done = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "Hello world!" {
		t.Fatalf("content = %q", got.String())
	}
	if !done {
		t.Fatal("expected done chunk")
	}
}

func TestStreamChatHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	err := c.StreamChat(context.Background(), "test", []Message{{Role: "user", Content: "hi"}}, func(Chunk) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("error = %v", err)
	}
}

func TestStreamChatCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher := w.(http.Flusher)
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"a"},"done":false}` + "\n"))
		flusher.Flush()
		close(started)
		// Block until client disconnects.
		<-r.Context().Done()
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	err := c.StreamChat(ctx, "test", []Message{{Role: "user", Content: "hi"}}, func(Chunk) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected cancel error")
	}
}

func TestStreamChatRequiresModel(t *testing.T) {
	c := NewClient("http://example.com")
	err := c.StreamChat(context.Background(), "", nil, func(Chunk) error { return nil })
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestStreamChatOllamaErrorField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"model not found"}` + "\n"))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	err := c.StreamChat(context.Background(), "missing", []Message{{Role: "user", Content: "hi"}}, func(Chunk) error {
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("error = %v", err)
	}
}

func TestPingOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
}
