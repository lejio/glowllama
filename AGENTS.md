# AGENTS.md

Guidance for humans and coding agents working on glowllama.

## What this is

glowllama is a terminal chat UI for local [Ollama](https://ollama.com). Assistant replies are live-rendered as markdown with [Glamour](https://github.com/charmbracelet/glamour) (Glow’s renderer).

It is **not** a fork of Glow or Ollama.

## Hard rules

1. Talk to Ollama only via HTTP (`/api/chat`, `/api/show`, `/api/create` as needed). Prefer `OLLAMA_HOST`.
2. **Never** shell out to `glow` or `ollama run` for the core chat path.
3. Re-render streaming markdown with Glamour; keep renders **throttled** (~30ms) so large models do not burn CPU.
4. Do **not** enable `WithMouseCellMotion` — it blocks native text selection. Bracketed paste stays on (Bubble Tea default).
5. Keep unit tests free of a live Ollama daemon (use `httptest`).
6. Prefer small packages under `internal/`; avoid new dependencies unless necessary.
7. Slash commands that start with `/` are handled in `internal/ui/slash.go` and must **never** be forwarded as user prompts (including unknown `/foo`).

## Layout

| Path | Role |
|------|------|
| `main.go` | CLI flags, ping Ollama, start Bubble Tea |
| `internal/ollama` | HTTP client: chat stream, show, create, cancel |
| `internal/render` | Glamour prose, full-width Chroma code panels, fence extract |
| `internal/ui` | Bubble Tea model + Ollama-compatible slash commands |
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

- Unit: client (`httptest`, eval stats, show/create/options, prompt_eval_count), render stabilize/throttle/full-width fences, UI token/done/cancel/tok/s, slash (`/clear`, `/set`, unknown `/foo`, `/load`), multiline `"""`, context meter (`num_ctx` resolve, ring).
- Manual smoke: `cmd/smoke` streams from a local model and Glamour-renders the result.
- UX: single-line input with `"""` multiline; footer is `/help to see all the commands`; header shows context ring (`used/max`); status shows live + final tok/s (unless `/set quiet`); `/c`/`/y` copy helpers; `/save` creates an Ollama model via `/api/create`. Native drag-select works because mouse capture is off. Code fences are split out and padded to wrap width so the panel background is continuous.

## Style

- Table-driven tests where cases differ only by input/output.
- Exported API surface stays small; TUI details stay in `internal/ui`.
- Errors from Ollama should be readable in the status/error line, not panics.
