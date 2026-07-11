package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/geneni/glowllama/internal/ollama"
)

func TestRunOneShotRenders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":[]}`))
		case "/api/chat":
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"# Hi\n\n**bold**"},"done":true}` + "\n"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var out bytes.Buffer
	cfg := Config{Style: "dark", Width: 60, Host: srv.URL, Stdout: &out, Stderr: &bytes.Buffer{}}
	client := ollama.NewClient(srv.URL)
	if err := RunOneShot(cfg, client, "test", "hello"); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Fatal("expected rendered output")
	}
}

func TestCmdList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"m:latest","size":1500000000,"modified_at":"2024-01-01"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var out bytes.Buffer
	cfg := Config{Host: srv.URL, Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := cmdList(cfg); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "m:latest") || !strings.Contains(s, "NAME") {
		t.Fatalf("output = %q", s)
	}
}

func TestCmdPs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[]}`))
		case "/api/ps":
			_, _ = w.Write([]byte(`{"models":[{"name":"m:latest","size":100,"size_vram":100,"expires_at":"forever"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var out bytes.Buffer
	cfg := Config{Host: srv.URL, Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := cmdPs(cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "m:latest") {
		t.Fatalf("%q", out.String())
	}
}

func TestRootHelp(t *testing.T) {
	var errOut bytes.Buffer
	// help shouldn't need network — but Root help path doesn't call newClient
	oldArgs := []string{"help"}
	cfg, rest, err := parseGlobal(oldArgs)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Stderr = &errOut
	cfg.Stdout = &bytes.Buffer{}
	if len(rest) != 1 || rest[0] != "help" {
		t.Fatalf("rest = %v", rest)
	}
	printHelp(cfg.Stderr)
	if !strings.Contains(errOut.String(), "run") {
		t.Fatalf("%q", errOut.String())
	}
}

func TestListClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"a:latest","size":1}]}`))
	}))
	defer srv.Close()
	c := ollama.NewClient(srv.URL)
	tags, err := c.List(context.Background())
	if err != nil || len(tags) != 1 || tags[0].Name != "a:latest" {
		t.Fatalf("%v %+v", err, tags)
	}
}
