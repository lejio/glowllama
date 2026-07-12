# AGENTS.md

Guidance for humans and coding agents working on glowllama.

## What this is

glowllama is a terminal chat UI for local [Ollama](https://ollama.com). Assistant replies are live-rendered as markdown with [Glamour](https://github.com/charmbracelet/glamour) (Glow’s renderer).

It is **not** a fork of Glow or Ollama.

## Hard rules

1. Talk to Ollama only via HTTP (`/api/chat`, `/api/show`, `/api/create`, `/api/tags`, `/api/ps` as needed). Prefer `OLLAMA_HOST`.
2. **Never** shell out to `glow` or `ollama` for chat/`run`/list/show/ps.
3. Re-render streaming markdown with Glamour; keep renders **throttled** (~30ms) so large models do not burn CPU.
4. Do **not** enable `WithMouseCellMotion` — it blocks native text selection. Bracketed paste stays on (Bubble Tea default).
5. Keep unit tests free of a live Ollama daemon (use `httptest`).
6. Prefer small packages: reusable libraries at module root (`chat`, `ollama`, `render`, `extension`, `agent`); app/TUI details under `internal/`. Avoid new dependencies unless necessary.
7. Slash commands that start with `/` are registered in `internal/ui` (see `builtins.go` / `command.go`) and must **never** be forwarded as user prompts (including unknown `/foo`).
8. Extension sidecars are an explicit trust boundary; the default Ollama path stays pure HTTP.

## Layout

| Path | Role |
|------|------|
| `main.go` | Entrypoint → `internal/cli` |
| `internal/cli` | Subcommands: `run`, `list`, `show`, `ps`, `extension`, TUI launch |
| `chat` | Neutral Message/Chunk/Provider interfaces |
| `ollama` | HTTP client implementing `chat.Provider` |
| `extension` | Drop-in pack manifest, recipes, sidecar client + tool runner |
| `agent` | Agent registry + entry dispatch (`builtin:echo`, `sidecar:…`) |
| `render` | Glamour prose, YAML theme registry, Chroma panels |
| `internal/config` | Config dir seed, `config.yaml` (see CONFIG.md), themes + extensions loading |
| `internal/provider` | Built-in provider registry (`ollama`, `openai` stub) |
| `internal/ui` | Bubble Tea model + slash-command registry |
| `themes/` | Canonical YAML theme packs |
| `examples/extensions/` | Sample drop-in packs |
| `.github/workflows/ci.yml` | vet, test -race, lint, build |

## Run

```bash
go run . [model]
go run . run "one-shot prompt"
go run . -s dark -w 100 qwen3-coder:30b
go run . list
```

Env: `OLLAMA_HOST`, `OLLAMA_MODEL`, `GLOWLLAMA_STYLE`, `GLOWLLAMA_WIDTH`, `GLOWLLAMA_CONFIG_DIR`.

User prefs: [CONFIG.md](CONFIG.md) (`config.yaml` host/model/session/ui). Themes: [THEME.md](THEME.md). Extensions: [EXTENSION.md](EXTENSION.md).

## Test

```bash
go test ./...
go test -race ./...
go vet ./...
```

Manual smoke against local Ollama (not CI):

```bash
go run ./cmd/smoke/
go run . run "Reply with **bold** only."
```

- Unit: client (`httptest`, eval stats, show/create/tags/ps), CLI `ParseRunArgs` + one-shot render, UI slash/multiline/context meter.
- Manual: `run` one-shot prints Glamour; bare `glowllama` opens TUI.
- UX: single-line input with `"""` multiline; placeholder mentions `/help`; header shows context ring (`used/max`); ←/→ recall prompts; Tab/↑↓ slash suggestions.
## Style

- Table-driven tests where cases differ only by input/output.
- Exported API surface stays small; TUI details stay in `internal/ui`.
- Errors from Ollama should be readable in the status/error line, not panics.
