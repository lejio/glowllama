# Hello extension pack

Sample drop-in pack for glowllama (YAML-only — no sidecar).

## Install

Copy this folder into your extensions directory (see `glowllama help`):

```bash
# when ~/.config/glowllama exists:
cp -R examples/extensions/hello ~/.config/glowllama/extensions/hello

# macOS Application Support (if that is your resolved dir):
cp -R examples/extensions/hello ~/Library/Application\ Support/glowllama/extensions/hello
```

Then:

```bash
glowllama extension list
# in the TUI: /hello
#            /hello-copy some text
#            /agent
#            /agent echo hi
```

**Security:** packs that ship a `bin/` sidecar are trust-equivalent to running that binary. This sample has no sidecar.
