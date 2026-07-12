package extension_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/geneni/glowllama/extension"
)

func TestVerifyFileSHA256(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bin")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := extension.FileSHA256Hex(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := extension.VerifyFileSHA256(path, sum); err != nil {
		t.Fatal(err)
	}
	if err := extension.VerifyFileSHA256(path, stringsToUpper(sum)); err != nil {
		t.Fatalf("case insensitive: %v", err)
	}
	if err := extension.VerifyFileSHA256(path, ""); err == nil {
		t.Fatal("expected empty hash error")
	}
	if err := extension.VerifyFileSHA256(path, "deadbeef"); err == nil {
		t.Fatal("expected short hash error")
	}
	bad := "0000000000000000000000000000000000000000000000000000000000000000"
	if err := extension.VerifyFileSHA256(path, bad); err == nil {
		t.Fatal("expected mismatch")
	}
}

func stringsToUpper(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'f' {
			c -= 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}
