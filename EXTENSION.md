# Extensions

Draft contributor guide: package layout and slash-command extensions.

**Status:** draft — may move into `docs/` or CONTRIBUTING later.

## 1. Package layout

glowllama is a terminal chat UI for local Ollama. Assistant replies are live-rendered as markdown (Glamour prose + full-width Chroma code panels).

Reusable libraries live at the module root. The binary wiring and TUI stay under `internal/` (not importable by other modules).

```mermaid
flowchart TB
  subgraph root ["github.com/geneni/glowllama"]
    main["main.go — entry → internal/cli"]
    ollama["ollama/ — public HTTP client"]
    render["render/ — public markdown + themes"]
    smoke["cmd/smoke/ — live Ollama smoke"]
    subgraph internalPkg ["internal/"]
      cli["cli/ — flags, subcommands, TUI launch"]
      ui["ui/ — Bubble Tea + slash registry"]
    end
  end
  main --> cli
  smoke --> ollama
  smoke --> render
```



### 1.1 Layout table


| Path            | Visibility | Role                                                    |
| --------------- | ---------- | ------------------------------------------------------- |
| `main.go`       | binary     | Thin entry; calls `cli.Root`                            |
| `ollama/`       | public     | Ollama HTTP client and shared message/chunk types       |
| `render/`       | public     | Glamour + Chroma + theme registry (`Chrome` + markdown) |
| `internal/cli/` | internal   | Subcommand dispatch; wires ollama + render + ui         |
| `internal/ui/`  | internal   | Chat TUI; `Backend` interface; slash `Command` registry |
| `cmd/smoke/`    | binary     | Live-daemon smoke (not CI)                              |


### 1.2 Dependency graph

```mermaid
flowchart LR
  main --> cli
  cli --> ollama
  cli --> render
  cli --> ui
  ui --> ollama
  ui --> render
  ui -. "Backend interface" .-> ollama
```



`*ollama.Client` satisfies `Backend`. Alternate providers can implement the same interface later.

Rules of thumb:

- `ollama` and `render` have no UI/CLI imports (leaves).
- `ui` depends on ollama types + `Backend`; `render` for streaming markdown.
- `cli` is the only package that wires everything for the binary.
- Alternate backends later: implement `ui.Backend`; do not hard-code `*ollama.Client` inside the TUI (`Config.Client` is already `Backend`).

### 1.3 Key files in `internal/ui`


| File               | Role                                                         |
| ------------------ | ------------------------------------------------------------ |
| `backend.go`       | `Backend` interface (chat/model service)                     |
| `command.go`       | `Command`, `CommandCtx`, `Suggestion`, registry              |
| `builtins.go`      | Built-in slash commands (`/help`, `/clear`, `/show`, …)      |
| `slash.go`         | `handleSlash` → registry lookup (unknown `/foo` never chats) |
| `suggest.go`       | Tab/↑↓ completions driven by the same registry               |
| `chrome.go`        | TUI styles from `render.Theme.Chrome`                        |
| `model.go`         | Bubble Tea `Model`; `Config.ExtraCommands` merged at `New`   |
| `session.go`       | Session options (`/set` …)                                   |
| `context_meter.go` | Header used/max token ring                                   |


## 2. Slash-command extensions

Slash commands that start with `/` are handled locally. They must **never** be forwarded to the model as a user prompt — including unknown commands like `/foo` (user sees a notice instead).

Adding a command should touch **one** registration site so that:

- Enter dispatch
- Tab / ↑↓ suggestions
- `/help` text

all stay in sync.

### 2.1 Command shape

```go
type Command struct {
	Names        []string  // e.g. "/c", "/copy"
	Usage        string    // suggestion /help usage, e.g. "/load [model]"
	Label        string    // short description
	HelpLine     string    // optional full /help line; else Names + Label
	RequiresArgs bool      // Enter drills into nested suggestions first
	Suggest      func(args []string, models []string) []Suggestion
	Run          func(ctx CommandCtx, args []string) CommandResult
}
```

`CommandCtx` helpers (prefer these over digging into `Model`):


| Helper               | Purpose                                |
| -------------------- | -------------------------------------- |
| `AppendNotice(text)` | Append styled notice to the transcript |
| `SetNotice(text)`    | Short status-line notice               |
| `SetError(text)`     | Error line                             |
| `ClearSession()`     | `/clear` behavior                      |
| `Model()`            | Escape hatch when you need more        |


`CommandResult{Quit: true}` exits the TUI (used by `/bye`, `/exit`, `/quit`).

### 2.2 How to add a built-in command (in-tree PR)

1. Open `internal/ui/builtins.go`.
2. Append a `Command` to the slice returned by `builtinCommands()`.
3. Implement `Run` (and `Suggest` if the command takes nested args).
4. Add a table-driven test in `slash_test.go` or `command_test.go`.
5. Run: `go test ./internal/ui/...`

Example (minimal):

```go
{
	Names: []string{"/ping"},
	Usage: "/ping",
	Label: "Health check notice",
	Run: func(ctx CommandCtx, _ []string) CommandResult {
		ctx.AppendNotice("pong")
		return CommandResult{}
	},
}
```

Example with nested suggestions (like `/show`):

```go
{
	Names:        []string{"/widget"},
	Usage:        "/widget [topic]",
	Label:        "Demo nested command",
	RequiresArgs: true,
	Suggest: func(args []string, _ []string) []Suggestion {
		prefix := ""
		if len(args) > 0 {
			prefix = args[len(args)-1]
		}
		// Filter your topic list by prefix…
		return []Suggestion{{
			Completion: "info",
			Display:    "info",
			Label:      "Widget info",
		}}
	},
	Run: func(ctx CommandCtx, args []string) CommandResult {
		if len(args) == 0 {
			ctx.AppendNotice("usage: /widget <topic>")
			return CommandResult{}
		}
		// …
		return CommandResult{}
	},
}
```

Do **not** add a parallel entry in a hard-coded suggest table — there isn't one anymore. Suggest metadata lives on the `Command`.

### 2.3 How to inject commands without editing builtins

When constructing the TUI from within this module (e.g. tests or a custom main under `cmd/`), pass `ExtraCommands` on `ui.Config`:

```go
m, err := ui.New(ui.Config{
	Model: "llama3.2",
	Host:  os.Getenv("OLLAMA_HOST"),
	ExtraCommands: []ui.Command{{
		Names: []string{"/ping"},
		Usage: "/ping",
		Label: "Health check notice",
		Run: func(ctx ui.CommandCtx, _ []string) ui.CommandResult {
			ctx.AppendNotice("pong")
			return ui.CommandResult{}
		},
	}},
})
```

Extra commands are merged after builtins at `New`. They appear in Tab suggestions and `/help` automatically.

**Note:** package `ui` is under `internal/`, so external Go modules cannot import it. Out-of-tree “plugins” are not supported yet; contribute builtins via PR or fork the binary entrypoint inside this repo.

### 2.4 Checklist

- [ ] `Command.Names` start with `/` and are lowercase-unique
- [ ] `Run` is non-nil
- [ ] `RequiresArgs` set if Enter should drill before running
- [ ] `Suggest` implemented when nested topics/models are needed
- [ ] Unknown `/…` still never reaches the model (registry default)
- [ ] `go test ./internal/ui/...` passes
- [ ] Manual: type `/` and Tab — your command appears; `/help` lists it

### 2.5 Related: themes and backends

- Themes (markdown **and** TUI chrome): see [THEME.md](THEME.md) — seeded YAML under the resolved config `themes/` dir (`glowllama help` prints the path), selected via `config.yaml`.
- Alternate backends: implement `ui.Backend`; pass as `Config.Client`.
- Message/Chunk types still live in package `ollama` for now.

## 3. Hard rules (do not regress)

- Talk to Ollama only via HTTP (`OLLAMA_HOST`). Never shell out to `ollama`/`glow` for chat, run, list, show, or ps.
- Throttle streaming markdown re-renders (~30ms).
- Do not enable `WithMouseCellMotion` (blocks native text selection).
- Unit tests must not require a live Ollama daemon (use `httptest`).
- Any input starting with `/` is a slash command path — never a chat prompt.

