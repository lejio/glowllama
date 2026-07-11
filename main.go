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
