package render

import (
	"strings"
	"testing"
)

func TestBackgroundDoesNotBleedAfterFence(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	md := "```ocaml\nlet x = 1\n```\n\n  3. Save and Run: Save this as hello.ml\n"
	out, err := r.Render(md)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out, "\n")
	proseIdx := -1
	for i, line := range lines {
		if strings.Contains(stripANSI(line), "Save and Run") {
			proseIdx = i
			break
		}
	}
	if proseIdx < 0 {
		t.Fatalf("prose line not found in %q", out)
	}
	if proseIdx > 0 {
		prev := lines[proseIdx-1]
		if strings.TrimSpace(stripANSI(prev)) == "" && strings.Contains(prev, "48;") {
			t.Fatalf("blank line above prose still has panel background: %q", prev)
		}
	}
	for i, line := range lines {
		if i >= proseIdx {
			break
		}
		if strings.Contains(line, "48;") && !strings.HasSuffix(line, "\x1b[0m") {
			t.Fatalf("L%d panel line missing trailing reset: %q", i, line)
		}
	}
}
