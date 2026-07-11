package render

import (
	"strings"
)

// Fence is one markdown fenced code block extracted for Chroma panel rendering.
type Fence struct {
	Lang string
	Code string
}

// segment is either prose markdown (Glamour) or a fenced code block (Chroma panel).
type segment struct {
	prose string
	fence *Fence
}

// ExtractFences returns all fenced code blocks in document order.
func ExtractFences(md string) []Fence {
	var out []Fence
	for _, seg := range splitMarkdown(md) {
		if seg.fence != nil {
			out = append(out, *seg.fence)
		}
	}
	return out
}

// splitMarkdown splits md into alternating prose and fence segments.
// An unclosed fence (odd opener) treats the remainder as fence body until EOF
// so streaming Stabilize + renderFence stay consistent.
func splitMarkdown(md string) []segment {
	if md == "" {
		return nil
	}
	lines := strings.Split(md, "\n")
	var segs []segment
	var prose strings.Builder
	inFence := false
	var lang string
	var code strings.Builder

	flushProse := func() {
		if prose.Len() == 0 {
			return
		}
		segs = append(segs, segment{prose: prose.String()})
		prose.Reset()
	}
	flushFence := func() {
		segs = append(segs, segment{fence: &Fence{
			Lang: lang,
			Code: strings.TrimRight(code.String(), "\n"),
		}})
		code.Reset()
		lang = ""
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if !inFence {
				flushProse()
				inFence = true
				lang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				continue
			}
			inFence = false
			flushFence()
			continue
		}
		if inFence {
			code.WriteString(line)
			code.WriteByte('\n')
			continue
		}
		prose.WriteString(line)
		prose.WriteByte('\n')
	}
	if inFence {
		// Unclosed fence: still emit as a fence (Stabilize may have closed it already).
		flushFence()
	} else {
		flushProse()
	}
	return segs
}
