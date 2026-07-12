package ollama

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamChatSendsOptionsAndFormat(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("unmarshal: %v", err)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"},"done":true}` + "\n"))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	opts := ChatOptions{
		Options: map[string]any{"temperature": 0.2},
		Format:  "json",
		Think:   true,
	}
	err := c.StreamChat(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}, Options: opts}, func(Chunk) error {
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["format"] != "json" {
		t.Fatalf("format = %v", got["format"])
	}
	if got["think"] != true {
		t.Fatalf("think = %v", got["think"])
	}
	options, ok := got["options"].(map[string]any)
	if !ok {
		t.Fatalf("options = %T %v", got["options"], got["options"])
	}
	if options["temperature"] != 0.2 {
		t.Fatalf("temperature = %v", options["temperature"])
	}
}

func TestShow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/show" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"license":"MIT","modelfile":"FROM x","parameters":"temp 0.7","template":"{{ .Prompt }}","system":"be nice","details":{"family":"qwen"}}`))
	}))
	defer srv.Close()

	info, err := NewClient(srv.URL).Show(context.Background(), "m")
	if err != nil {
		t.Fatal(err)
	}
	if info.License != "MIT" || info.Details["family"] != "qwen" {
		t.Fatalf("%+v", info)
	}
}

func TestCreateModel(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/create" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success"}`))
	}))
	defer srv.Close()

	err := NewClient(srv.URL).CreateModel(context.Background(), "saved", "base", "sys", []Message{
		{Role: "user", Content: "hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["model"] != "saved" || got["from"] != "base" || got["system"] != "sys" {
		t.Fatalf("%v", got)
	}
	msgs, ok := got["messages"].([]any)
	if !ok || len(msgs) != 1 {
		t.Fatalf("messages = %v", got["messages"])
	}
}

func TestParseOptionValue(t *testing.T) {
	cases := []struct {
		in   string
		want any
	}{
		{"true", true},
		{"false", false},
		{"42", int64(42)},
		{"0.5", 0.5},
		{"hello", "hello"},
	}
	for _, tc := range cases {
		got := ParseOptionValue(tc.in)
		if got != tc.want {
			t.Errorf("ParseOptionValue(%q) = %v (%T), want %v (%T)", tc.in, got, got, tc.want, tc.want)
		}
	}
}
