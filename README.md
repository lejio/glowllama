# glowllama

Live Ollama chat in the terminal with **Glamour** markdown rendering (the engine behind [Glow](https://github.com/charmbracelet/glow)).

`ollama run` prints raw markdown. Glow only renders finished documents. glowllama streams from Ollama’s HTTP API and re-renders the growing reply as tokens arrive.

## Requirements

- Go 1.22+
- [Ollama](https://ollama.com) running locally
- A pulled model (default: `qwen3-coder:30b`)

## Install

```bash
go install github.com/geneni/glowllama@latest
```

Or from this repo:

```bash
go build -o glowllama .
```

## Usage

```bash
# interactive TUI (default model)
glowllama
glowllama qwen3-coder:30b

# one-shot prompt → Glamour on stdout (uses default / OLLAMA_MODEL)
glowllama run "create a hello world script in Java"

# one-shot with explicit model
glowllama run qwen3-coder:30b "explain this error"

# interactive TUI via run (model must be local)
glowllama run qwen3-coder:30b

# inspect Ollama (HTTP; no shell-out)
glowllama list
glowllama show qwen3-coder:30b
glowllama ps

# style + wrap + host
glowllama -s dark -w 100 run "say hi"
glowllama -host http://127.0.0.1:11434 list
```

### Commands

| Command | Behavior |
|---------|----------|
| *(none)* / `[model]` | Interactive TUI |
| `run [model] [prompt…]` | One-shot Glamour print, or TUI if no prompt / known model only |
| `list`, `ls` | Local models (`GET /api/tags`) |
| `show <model> [topic]` | Model metadata (`info`, `license`, `modelfile`, …) |
| `ps` | Running models (`GET /api/ps`) |
| `extension list` | Installed drop-in extension packs |
| `help` | Command help |

glowllama talks to a **running** Ollama server over HTTP. It does not replace `ollama serve` or shell out to the `ollama` CLI.

### Keys

| Key | Action |
|-----|--------|
| Enter | Send prompt or slash command; with suggestions, open the next arg page when needed; in `"""` multiline, newline (or submit when closing `"""`) |
| `"""` … `"""` | Multiline prompt (start with `"""`, end with `"""`) |
| Tab | Accept slash-command suggestion |
| ↑ / ↓ | Cycle slash suggestions (prefills the input) |
| ← / → | Previous / next submitted prompt (when suggestions are not open) |
| Ctrl+J | Insert newline without sending |
| PgUp / PgDn | Scroll transcript |
| Ctrl+C | Cancel generation (or quit if idle) |
| Esc | Back one suggestion page |
| Ctrl+D | Quit (when idle) |

The input is one line by default. The placeholder points to `/help` for commands.

### Context meter

After each reply, the header shows a Unicode ring and `used/max` tokens:

- **used** = Ollama `prompt_eval_count + eval_count` from the last turn
- **max** = effective `num_ctx` (session `/set parameter num_ctx`, else Modelfile parameters from `/api/show`, else model `*.context_length`)

### Slash commands

Type `/help` in the TUI for the full list. Ollama-compatible session commands (handled locally — never sent as chat text):

| Command | Action |
|---------|--------|
| `/help`, `/?` | Show command list |
| `/help shortcuts` | Show keybindings |
| `/clear` | Clear chat history and transcript (keeps system message) |
| `/show <topic>` | Show model metadata (`info`, `license`, `modelfile`, `parameters`, `system`, `template`) |
| `/load <model>` | Switch model and clear chat |
| `/agent [id] […]` | List or run extension agents (scaffold) |
| `/save <name>` | Create a derived Ollama model from this session (`/api/create`) |
| `/set parameter <name> <value>` | Persist option for every `/api/chat` |
| `/set system …` | Set system prompt |
| `/set history` / `nohistory` | Keep full context, or send only system + latest turn |
| `/set wordwrap` / `nowordwrap` | Toggle wrap width |
| `/set format json` / `noformat` | JSON mode on/off |
| `/set verbose` / `quiet` | Show or hide tok/s |
| `/set think` / `nothink` [level] | Pass `think` on chat |
| `/bye`, `/exit`, `/quit` | Quit |

glowllama extras:

| Command | Action |
|---------|--------|
| `/c` or `/copy` | Copy last assistant reply (raw markdown) |
| `/y` | Copy last fenced code block (source only) |
| `/y 2` | Copy code block 2 (1-based) from that reply |

Unknown `/…` commands print a help-style error and are **not** forwarded to the model.

`/save` creates an Ollama model (same as upstream `ollama run` `/save`), not a local transcript file.

### Selection and paste

Mouse capture is disabled so you can drag-select transcript text and use your terminal’s copy (Cmd/Ctrl+C). Paste into the input box normally (bracketed paste is on by default).

For large code blocks, prefer **`/y`** or **`/y n`** instead of trying to drag-select while scrolling.

Fenced code is drawn as a full-width background panel. While a reply is in flight, the status line shows **loading model…**, **thinking…**, or **generating…** (with a live tok/s estimate when verbose). After a reply finishes it shows Ollama’s reported rate.

### Environment

| Variable | Meaning |
|----------|---------|
| `OLLAMA_HOST` | Base URL (default `http://localhost:11434`) |
| `OLLAMA_MODEL` | Default model if no arg is given |
| `GLOWLLAMA_STYLE` | Default theme name (overrides `config.yaml`) |
| `GLOWLLAMA_WIDTH` | Default wrap width (overrides `config.yaml`) |
| `GLOWLLAMA_CONFIG_DIR` | Override config directory (default: user config `glowllama/`) |
| `GLOWLLAMA_PROVIDER` | Chat provider id (default `ollama`; overrides `config.yaml`) |
| `GLOWLLAMA_ALLOW_SIDECARS` | Allow extension sidecar binaries (`true`/`false`; default off) |

## Docs site

An Astro landing page and example-rich docs live under [`web/`](web/):

```bash
cd web
npm install
npm run dev
```

Then open [http://localhost:4321](http://localhost:4321). The site covers getting started, CLI, slash commands, configuration, themes, and extensions.

## Config, themes, and extensions

On first run, glowllama seeds a config directory with `config.yaml`, `themes/dark.yaml` + `themes/light.yaml`, and an empty `extensions/` folder.

On macOS the default seed path is `~/Library/Application Support/glowllama/`. If `~/.config/glowllama/` already exists, that directory is preferred. Override with `GLOWLLAMA_CONFIG_DIR`. `glowllama help` prints the resolved path.

```yaml
# config.yaml (in the resolved config dir) — see CONFIG.md for the full schema
style: dark
provider: ollama
host: http://localhost:11434
model: qwen3-coder:30b
allow_sidecars: false
session:
  verbose: true
ui:
  show_tokens: true
  show_context: true
  user_label: "You"
  assistant_label: "Assistant"
```

```bash
cp themes/sepia.yaml ~/Library/Application\ Support/glowllama/themes/  # or ~/.config/glowllama/themes/
glowllama -s sepia

# drop-in extension pack (copy a folder):
cp -R examples/extensions/hello ~/.config/glowllama/extensions/hello
glowllama extension list
```

See [CONFIG.md](CONFIG.md) for `config.yaml`, [THEME.md](THEME.md) for themes, and [EXTENSION.md](EXTENSION.md) for providers, packs, agents, and the sidecar protocol.

## Develop

```bash
go test ./...
go test -race ./...
go vet ./...
go build -o glowllama .

# optional: stream + render against local Ollama
go run ./cmd/smoke/
```

## License

MIT
