package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestExtractFences(t *testing.T) {
	md := "intro\n\n```go\nfmt.Println(1)\n```\n\nmid\n\n```\nplain\n```\n"
	fences := ExtractFences(md)
	if len(fences) != 2 {
		t.Fatalf("len = %d", len(fences))
	}
	if fences[0].Lang != "go" || fences[0].Code != "fmt.Println(1)" {
		t.Fatalf("fence0 = %+v", fences[0])
	}
	if fences[1].Lang != "" || fences[1].Code != "plain" {
		t.Fatalf("fence1 = %+v", fences[1])
	}
}

func TestExtractFencesEmpty(t *testing.T) {
	if len(ExtractFences("no fences here")) != 0 {
		t.Fatal("expected none")
	}
}

func TestSplitMarkdownUnclosed(t *testing.T) {
	segs := splitMarkdown("before\n```py\nx = 1\n")
	if len(segs) != 2 || segs[1].fence == nil {
		t.Fatalf("segs = %+v", segs)
	}
	if segs[1].fence.Lang != "py" || segs[1].fence.Code != "x = 1" {
		t.Fatalf("fence = %+v", segs[1].fence)
	}
}

func TestCodeBlockPaddedToWidth(t *testing.T) {
	const width = 40
	r, err := New(Options{Style: "dark", Width: width})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("```go\nx\n```")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "48;") {
		t.Fatalf("expected background ANSI, got %q", out)
	}
	foundWide := false
	for _, line := range strings.Split(out, "\n") {
		if lipgloss.Width(line) >= width {
			foundWide = true
			break
		}
	}
	if !foundWide {
		t.Fatalf("expected a full-width padded line in %q", out)
	}
}

func TestCodeBlockTabsHaveBackground(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 40})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("```go\nif true {\n\treturn 1\n}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "\t") {
		t.Fatal("rendered code should not contain literal tabs")
	}

	var indentLine string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "return") {
			indentLine = line
			break
		}
	}
	if indentLine == "" {
		t.Fatal("missing return line")
	}
	// Indentation must be painted: background CSI should appear before "return".
	idx := strings.Index(indentLine, "return")
	if idx < 0 {
		t.Fatal("return not found")
	}
	prefix := indentLine[:idx]
	if !strings.Contains(prefix, "48;") {
		t.Fatalf("indent before return lacks background: %q", indentLine)
	}
}

func TestPlainFenceLinesHaveBackground(t *testing.T) {
	r, err := New(Options{Style: "dark", Width: 40})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("```\nThis is plain prose in a fence.\nSecond line.\n```")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(stripANSI(line)) == "" && !strings.Contains(line, "48;") {
			// empty padded row must still carry background
			if lipgloss.Width(line) > 0 && !strings.Contains(line, "48;") {
				t.Fatalf("L%d empty pad lacks bg: %q", i, line)
			}
		}
		holes := visibleWithoutBG(line)
		if len(holes) > 0 {
			t.Fatalf("L%d has unstyled text %v in %q", i, holes, line)
		}
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if inEsc {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			inEsc = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func visibleWithoutBG(line string) []string {
	var holes []string
	activeBG := false
	i := 0
	for i < len(line) {
		if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && !((line[j] >= 'A' && line[j] <= 'Z') || (line[j] >= 'a' && line[j] <= 'z')) {
				j++
			}
			if j < len(line) && line[j] == 'm' {
				seq := line[i+2 : j]
				if seq == "" || seq == "0" {
					activeBG = false
				} else if strings.Contains(seq, "48") {
					activeBG = true
				} else if strings.Contains(seq, "49") {
					activeBG = false
				}
			}
			if j < len(line) {
				i = j + 1
			} else {
				break
			}
			continue
		}
		start := i
		for i < len(line) && line[i] != '\x1b' {
			i++
		}
		run := line[start:i]
		if run != "" && !activeBG {
			holes = append(holes, run)
		}
	}
	return holes
}

func TestExpandTabs(t *testing.T) {
	got := expandTabs("a\tb\n\tc", 4)
	want := "a   b\n    c"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
