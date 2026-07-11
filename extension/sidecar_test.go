package extension_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/geneni/glowllama/chat"
	"github.com/geneni/glowllama/extension"
)

func TestSidecarPing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell sidecar fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "sidecar.sh")
	script := "#!/bin/sh\nread line\necho '{\"ok\":true}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sum, err := extension.FileSHA256Hex(bin)
	if err != nil {
		t.Fatal(err)
	}
	p := extension.NewSidecarProvider("test", bin, sum)
	if err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestSidecarStreamChat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell sidecar fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "sidecar.sh")
	script := "#!/bin/sh\nread line\necho '{\"event\":\"chunk\",\"content\":\"hi\"}'\necho '{\"event\":\"done\"}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sum, err := extension.FileSHA256Hex(bin)
	if err != nil {
		t.Fatal(err)
	}
	p := extension.NewSidecarProvider("test", bin, sum)
	var got string
	err = p.StreamChat(context.Background(), chat.ChatRequest{
		Model:    "m",
		Messages: []chat.Message{{Role: "user", Content: "q"}},
	}, func(c chat.Chunk) error {
		got += c.Message.Content
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "hi" {
		t.Fatalf("got %q", got)
	}
}

func TestSidecarRefusesBadHash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell sidecar fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "sidecar.sh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := "0000000000000000000000000000000000000000000000000000000000000000"
	p := extension.NewSidecarProvider("test", bin, bad)
	if err := p.Ping(context.Background()); err == nil {
		t.Fatal("expected hash mismatch")
	}
}

func TestSidecarTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell sidecar fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "sidecar.sh")
	script := "#!/bin/sh\nread line\necho '{\"event\":\"text\",\"content\":\"tool-out\"}'\necho '{\"event\":\"done\"}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sum, err := extension.FileSHA256Hex(bin)
	if err != nil {
		t.Fatal(err)
	}
	p := extension.NewSidecarProcess(bin, sum)
	var got string
	err = p.Tool(context.Background(), "run", "in", func(ev extension.ToolEvent) error {
		if ev.Type == "text" {
			got += ev.Content
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "tool-out" {
		t.Fatalf("got %q", got)
	}
}

func TestSidecarToolRefusesBadHash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell sidecar fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "sidecar.sh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := "0000000000000000000000000000000000000000000000000000000000000000"
	p := extension.NewSidecarProcess(bin, bad)
	err := p.Tool(context.Background(), "run", "x", func(extension.ToolEvent) error { return nil })
	if err == nil {
		t.Fatal("expected hash mismatch")
	}
}
