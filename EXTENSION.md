# Extensions

Contributor and author guide for glowllama’s extension model.

**Status:** scaffolding — cloud providers and real agents are interfaces/stubs; drop-in packs, declarative recipes, and sidecar tools work today. Wasm plugins are not implemented.

## 1. Two ways to extend

| Kind | How installed | What it can do |
|------|---------------|----------------|
| **Built-in provider** | Compiled into the binary; selected via `config.yaml` `provider:` | Full `chat.Provider` (Ollama today; OpenAI stub reserved) |
| **Drop-in pack** | Copy/unzip/clone a folder into `$CONFIG/glowllama/extensions/<id>/` | Declarative slash recipes, agents (`builtin:` / `sidecar:`), optional sidecar provider |

Themes stay separate under `themes/` (see [THEME.md](THEME.md)).

```mermaid
flowchart TB
  subgraph host [glowllama binary]
    cli[internal/cli]
    ui[internal/ui]
    builtins[internal/provider]
    loader[extension.LoadDir]
  end
  subgraph public [public packages]
    chatPkg[chat]
    extPkg[extension]
    agentPkg[agent]
    ollamaPkg[ollama]
    renderPkg[render]
  end
  subgraph disk ["$CONFIG/glowllama"]
    themes[themes]
    packs[extensions]
  end
  cli --> loader
  loader --> packs
  cli --> builtins
  builtins --> ollamaPkg
  ui --> chatPkg
  ui --> agentPkg
```

## 2. Install a pack (drag / copy)

1. Find your config dir: `glowllama help` (printed under **Config:**).
2. Ensure `extensions/` exists (created on first run).
3. Copy a pack folder so it looks like:

```text
$CONFIG/glowllama/extensions/hello/extension.yaml
```

Example from this repo:

```bash
cp -R examples/extensions/hello ~/.config/glowllama/extensions/hello
# or Application Support path on macOS — use the path from glowllama help
glowllama extension list
```

Then in the TUI: `/hello`, `/hello-copy hi`, `/agent`, `/agent echo hi`.

`glowllama extension install <url>` is **not** implemented yet (documented for later).

**Security:** sidecars are **disabled by default**. Enabling them runs a third-party binary with your user privileges. Prefer YAML-only packs (`extension.yaml` without `provider.sidecar`) unless you trust the author and have verified the binary hash.

## 3. Pack layout and manifest

```text
extensions/my-ext/
  extension.yaml    # required
  bin/…             # optional sidecar
  README.md         # optional
```

### `extension.yaml` (api_version: 1)

```yaml
api_version: 1
id: hello
name: Hello
description: Sample pack
commands:
  - names: ["/hello"]
    usage: "/hello"
    label: Notice from extension
    notice: "hello from extension pack"   # shorthand notice action
  - names: ["/hello-copy"]
    usage: "/hello-copy [text]"
    label: Notice and copy
    actions:
      - type: notice
        text: "copied: {{args}}"
      - type: copy
        text: "{{args}}"
agents:
  - id: echo
    label: Echo agent
    entry: builtin:echo                   # or sidecar:<toolname>
provider:                                 # optional; requires allow_sidecars + hash
  id: hello-cloud
  sidecar: bin/hello-ext
  sidecar_sha256: "<64 hex chars from shasum -a 256>"
```

Startup loads every subdirectory with a valid `extension.yaml`. Invalid packs are skipped with a stderr warning.

### Declarative recipe verbs

Each command needs `notice` and/or `actions`. If both are set, the notice runs first, then the action list.

| `type` | Fields | Effect |
|--------|--------|--------|
| `notice` | `text` | Status/notice line (`{{args}}` → joined slash args) |
| `copy` | `text` | Copy to clipboard |
| `open` | `url` | Open `http://` or `https://` URL via the OS |

Unknown action types are rejected at load time. Recipes never run pack code — only host-implemented verbs.

### Enabling sidecars

1. Compute the hash of the binary you built or audited:

```bash
shasum -a 256 bin/hello-ext
# or: sha256sum bin/hello-ext
```

2. Put that digest in `extension.yaml` as `sidecar_sha256`.

3. Opt in via config (default is off):

```yaml
# config.yaml
allow_sidecars: true
```

Or: `export GLOWLLAMA_ALLOW_SIDECARS=true`.

Without both the opt-in and a matching hash, glowllama skips registering the sidecar (commands/agents in the same pack still load) and prints a stderr warning. The hash is checked again before every sidecar process start. Agents with `entry: sidecar:…` fail at run time with a clear error if the tool runner was not registered.

## 4. Public packages

| Package | Role |
|---------|------|
| [`chat/`](chat/) | `Message`, `Chunk`, `ChatRequest`, `Provider`, optional capabilities |
| [`extension/`](extension/) | Manifest parse, `LoadDir`, sidecar client + tool runner |
| [`agent/`](agent/) | Agent registry + entry dispatch (`builtin:echo`, `sidecar:…`) |
| [`ollama/`](ollama/) | Ollama HTTP client implementing `chat.Provider` + catalog/show/ps/create |
| [`render/`](render/) | Markdown + themes |

`internal/ui` stays private. Out-of-tree Go modules can import the public packages and wire a custom `cmd/`; they cannot import `internal/ui`.

### Provider interface (cloud-ready)

```go
type Provider interface {
    ID() string
    Ping(ctx context.Context) error
    StreamChat(ctx context.Context, req ChatRequest, onChunk func(Chunk) error) error
}

// Optional (type-assert): ModelCatalog, ModelInspector, RunningModels, ModelFactory
```

Built-in selection:

```yaml
# config.yaml
provider: ollama   # or openai (stub — returns not implemented)
```

Flags/env: `-provider`, `GLOWLLAMA_PROVIDER`.

In-tree providers register in [`internal/provider`](internal/provider/). Sidecar providers from packs register at startup only when `allow_sidecars` is on, `sidecar_sha256` is set, and the file hash matches.

## 5. Sidecar protocol (scaffold)

Stdio NDJSON. Host writes one request line; plugin replies with events.

Host → plugin:

```json
{"op":"ping"}
{"op":"chat","model":"…","messages":[{"role":"user","content":"…"}]}
{"op":"tool","name":"run","input":"…"}
```

Plugin → host:

```json
{"ok":true}
{"event":"chunk","content":"…"}
{"event":"text","content":"…"}
{"event":"done"}
{"error":"…"}
```

`ping` / `chat` power `chat.Provider`. `tool` powers agents with `entry: sidecar:<name>` (the `<name>` is sent as `name`). See [`extension/sidecar.go`](extension/sidecar.go).

## 6. Agents (scaffold)

- Packs declare `agents:` entries; they appear in `/agent` and Tab suggestions.
- `/agent` lists; `/agent <id> [input…]` runs by `entry`:
  - `builtin:echo` (default if empty) — in-process echo stub
  - `sidecar:<toolname>` — pack sidecar `op=tool` (requires allow_sidecars + matching hash)
- No multi-step tool loop against a model yet — types live in [`agent/`](agent/).

## 7. Slash commands (in-tree)

Built-ins still live in [`internal/ui/builtins.go`](internal/ui/builtins.go). Declarative pack commands merge as `ExtraCommands` at TUI start.

Rules:

- Any input starting with `/` is a command path — never a chat prompt.
- Unknown `/foo` still never reaches the model.

## 8. Hard rules (do not regress)

- Talk to Ollama only via HTTP (`OLLAMA_HOST`). Never shell out to `ollama`/`glow` for core chat/list/show/ps.
- Throttle streaming markdown re-renders (~30ms).
- Do not enable `WithMouseCellMotion`.
- Unit tests must not require a live Ollama daemon (`httptest`).
- Extension sidecars are an explicit trust boundary (not used for the default Ollama path).

## 9. Future: Wasm

A sandboxed Wasm (WASI) runtime may be added later for untrusted logic with capped capabilities. It would sit beside sidecars, not replace them: sidecars remain the path for full native tools; Wasm for constrained pack logic. Not implemented in this release.

## 10. Checklist (drop-in pack)

- [ ] Folder under `extensions/<id>/` with `extension.yaml`
- [ ] `api_version: 1` and unique `id`
- [ ] Command names start with `/` and include `notice` and/or `actions`
- [ ] Action types only `notice` / `copy` / `open` (http(s) URLs for open)
- [ ] Sidecar agents use `entry: sidecar:<toolname>` plus `provider.sidecar` + `sidecar_sha256` when needed
- [ ] `glowllama extension list` shows the pack
- [ ] Manual: `/hello` (or your command) and `/agent` if declared
