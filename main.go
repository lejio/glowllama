// Command glowllama is a terminal chat UI for local Ollama with live Glamour
// markdown rendering. All Ollama traffic goes over HTTP; see internal/cli for
// flags, subcommands, and TUI launch.
package main

import (
	"fmt"
	"os"

	"github.com/geneni/glowllama/internal/cli"
)

func main() {
	if err := cli.Root(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "glowllama: %v\n", err)
		os.Exit(1)
	}
}
