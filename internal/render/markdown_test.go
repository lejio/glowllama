package render

import (
	"strings"
	"testing"
	"time"
)

func TestStabilizeOddFence(t *testing.T) {
	in := "before\n```go\nfmt.Println(1)"
	out := Stabilize(in)
	if !strings.HasSuffix(out, "```") {
		t.Fatalf("expected closing fence, got %q", out)
	}
	// Even count after stabilize.
	count := strings.Count(out, "```")
	if count%2 != 0 {
		t.Fatalf("fence count = %d", count)
	}
}

func TestStabilizeEvenFenceUnchanged(t *testing.T) {
	in := "```\ncode\n```"
	out := Stabilize(in)
	if out != in {
		t.Fatalf("got %q want %q", out, in)
	}
}

func TestStabilizeEmptyAndPlain(t *testing.T) {
	if Stabilize("") != "" {
		t.Fatal("empty")
	}
	plain := "hello **world**"
	if Stabilize(plain) != plain {
		t.Fatal("plain changed")
	}
}

func TestRenderMarkdown(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("# Hello\n\nWorld")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatal("expected non-empty ANSI output")
	}
	if !strings.Contains(out, "Hello") {
		t.Fatalf("missing heading text in %q", out)
	}
}

func TestRenderEmpty(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 40})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("")
	if err != nil {
		t.Fatal(err)
	}
	if out != "" {
		t.Fatalf("got %q", out)
	}
}

func TestRenderThrottled(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 40, Throttle: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	_, ok, err := r.RenderThrottled("# A")
	if err != nil || !ok {
		t.Fatalf("first render ok=%v err=%v", ok, err)
	}
	_, ok, err = r.RenderThrottled("# B")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected throttle skip")
	}
	time.Sleep(60 * time.Millisecond)
	_, ok, err = r.RenderThrottled("# C")
	if err != nil || !ok {
		t.Fatalf("after wait ok=%v err=%v", ok, err)
	}
}

func TestCodeBlockHasBackground(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	code, err := r.Render("```go\nfmt.Println(1)\n```")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := r.Render("just a paragraph of text")
	if err != nil {
		t.Fatal(err)
	}
	if code == plain {
		t.Fatal("code and plain should differ")
	}
	if !strings.Contains(code, "48;") {
		t.Fatalf("expected background ANSI (48;) in code output, got %q", code)
	}
}
