package ollama

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListAndListRunning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"x:latest","model":"x:latest","size":42}]}`))
		case "/api/ps":
			_, _ = w.Write([]byte(`{"models":[{"name":"x:latest","size":42,"size_vram":40}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	tags, err := c.List(context.Background())
	if err != nil || len(tags) != 1 || tags[0].Size != 42 {
		t.Fatalf("list: %v %+v", err, tags)
	}
	running, err := c.ListRunning(context.Background())
	if err != nil || len(running) != 1 || running[0].SizeVRAM != 40 {
		t.Fatalf("ps: %v %+v", err, running)
	}
	ok, err := c.HasModel(context.Background(), "x:latest")
	if err != nil || !ok {
		t.Fatalf("HasModel: %v %v", err, ok)
	}
	loaded, err := c.IsRunning(context.Background(), "x")
	if err != nil || !loaded {
		t.Fatalf("IsRunning: %v %v", err, loaded)
	}
	loaded, err = c.IsRunning(context.Background(), "missing")
	if err != nil || loaded {
		t.Fatalf("IsRunning missing: %v %v", err, loaded)
	}
}
