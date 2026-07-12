package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/ollama"
)

// ringGlyph returns a Unicode ring for pct in [0,1] (empty → full).
func ringGlyph(pct float64) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	rings := []string{"○", "◔", "◑", "◕", "●"}
	idx := int(pct * float64(len(rings)-1))
	if idx >= len(rings) {
		idx = len(rings) - 1
	}
	return rings[idx]
}

func formatTokens(n int) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 10_000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	case n < 1_000_000:
		return fmt.Sprintf("%dk", n/1000)
	default:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
}

// resolveNumCtx picks the effective context window: session Options.num_ctx
// wins, then Modelfile parameters, then model_info *.context_length.
func resolveNumCtx(opts map[string]any, info *ollama.ShowResponse) int {
	if n := numCtxFromOptions(opts); n > 0 {
		return n
	}
	if info == nil {
		return 0
	}
	if n := numCtxFromParameters(info.Parameters); n > 0 {
		return n
	}
	return contextLengthFromModelInfo(info.ModelInfo)
}

func numCtxFromOptions(opts map[string]any) int {
	if opts == nil {
		return 0
	}
	v, ok := opts["num_ctx"]
	if !ok {
		return 0
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err == nil {
			return n
		}
	}
	return 0
}

func numCtxFromParameters(parameters string) int {
	for _, line := range strings.FieldsFunc(parameters, func(r rune) bool {
		return r == '\n' || r == '\r'
	}) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "num_ctx" {
			n, err := strconv.Atoi(fields[1])
			if err == nil && n > 0 {
				return n
			}
		}
	}
	// Fallback: some Modelfiles put PARAMETER lines on one line.
	fields := strings.Fields(parameters)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "num_ctx" {
			n, err := strconv.Atoi(fields[i+1])
			if err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

func contextLengthFromModelInfo(info map[string]any) int {
	if info == nil {
		return 0
	}
	for k, v := range info {
		if !strings.HasSuffix(k, ".context_length") {
			continue
		}
		switch t := v.(type) {
		case float64:
			if int(t) > 0 {
				return int(t)
			}
		case int:
			if t > 0 {
				return t
			}
		case int64:
			if int(t) > 0 {
				return int(t)
			}
		case string:
			n, err := strconv.Atoi(t)
			if err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

func (m *Model) refreshContextMax(info *ollama.ShowResponse) {
	m.ctxMax = resolveNumCtx(m.session.Options, info)
}

func (m *Model) fetchAndRefreshContextMax() {
	insp, ok := chat.AsInspector(m.client)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	info, err := insp.Show(ctx, m.cfg.Model)
	if err != nil {
		return
	}
	m.refreshContextMax(info)
}

// contextMeterView is the header ring "glyph used/max" (warn style at ≥80%).
func (m Model) contextMeterView() string {
	if m.ctxMax <= 0 {
		return ""
	}
	if m.ctxUsed <= 0 {
		return m.styles.meter.Render(fmt.Sprintf("○ —/%s", formatTokens(m.ctxMax)))
	}
	pct := float64(m.ctxUsed) / float64(m.ctxMax)
	if pct > 1 {
		pct = 1
	}
	style := m.styles.meter
	if pct >= 0.8 {
		style = m.styles.meterWarn
	}
	return style.Render(fmt.Sprintf("%s %s/%s", ringGlyph(pct), formatTokens(m.ctxUsed), formatTokens(m.ctxMax)))
}
