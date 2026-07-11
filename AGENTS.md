# AGENTS.md

Guidance for humans and coding agents working on glowllama.

## What this is

glowllama is a terminal chat UI for local [Ollama](https://ollama.com). Assistant replies are live-rendered as markdown with [Glamour](https://github.com/charmbracelet/glamour) (Glow’s renderer).

It is **not** a fork of Glow or Ollama.

## Hard rules

1. Talk to Ollama only via HTTP `POST /api/chat` (streaming NDJSON). Prefer `OLLAMA_HOST`.
2. **Never** shell out to `glow` or `ollama run` for the core chat path.
3. Re-render streaming markdown with Glamour; keep renders **throttled** (~30ms) so large models do not burn CPU.
4. Keep unit tests free of a live Ollama daemon (use `httptest`).
5. Prefer small packages under `internal/`; avoid new dependencies unless necessary.

## Layout

| Path | Role |
|------|------|
| `main.go` | CLI flags, ping Ollama, start Bubble Tea |
| `internal/ollama` | HTTP client, NDJSON stream, cancel |
| `internal/render` | Glamour wrapper, fence stabilize, throttle |
| `internal/ui` | Bubble Tea model (viewport + textarea) |
| `.github/workflows/ci.yml` | vet, test -race, lint, build |

## Run

```bash
go run . [model]
go run . -s dark -w 100 qwen3-coder:30b
```

Env: `OLLAMA_HOST`, `OLLAMA_MODEL`, `GLOWLLAMA_STYLE`, `GLOWLLAMA_WIDTH`.

## Test

```bash
go test ./...
go test -race ./...
go vet ./...
```

Manual smoke against local Ollama (not CI):

```bash
go run ./cmd/smoke/
```

- Unit: client (`httptest`), render stabilize/throttle, UI token/done/cancel helpers.
- Manual smoke: `cmd/smoke` streams from a local model and Glamour-renders the result.

## Style

- Table-driven tests where cases differ only by input/output.
- Exported API surface stays small; TUI details stay in `internal/ui`.
- Errors from Ollama should be readable in the status/error line, not panics.
