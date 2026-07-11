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
# default model (qwen3-coder:30b or OLLAMA_MODEL)
glowllama

# explicit model
glowllama qwen3-coder:30b

# style + wrap width (Glow-like flags)
glowllama -s dark -w 100

# custom Ollama host
glowllama -host http://127.0.0.1:11434 llama3.2
```

### Keys

| Key | Action |
|-----|--------|
| Enter | Send |
| Ctrl+J | Newline |
| Ctrl+C | Cancel generation (or quit if idle) |
| Esc / Ctrl+D | Quit (when idle) |
| `/bye` | Quit |

### Environment

| Variable | Meaning |
|----------|---------|
| `OLLAMA_HOST` | Base URL (default `http://localhost:11434`) |
| `OLLAMA_MODEL` | Default model if no arg is given |
| `GLOWLLAMA_STYLE` | Default Glamour style |
| `GLOWLLAMA_WIDTH` | Default wrap width |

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
# glowllama
