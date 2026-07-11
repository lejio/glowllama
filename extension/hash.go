package extension

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// FileSHA256Hex returns the lowercase hex SHA-256 digest of path.
func FileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// VerifyFileSHA256 checks that path's contents match wantHex (SHA-256, 64 hex chars).
// Comparison is constant-time on the decoded digests so timing does not leak
// which bytes differed (defense in depth for the trust gate).
func VerifyFileSHA256(path, wantHex string) error {
	wantHex = strings.ToLower(strings.TrimSpace(wantHex))
	if wantHex == "" {
		return fmt.Errorf("sidecar_sha256 is required")
	}
	want, err := hex.DecodeString(wantHex)
	if err != nil || len(want) != sha256.Size {
		return fmt.Errorf("sidecar_sha256 must be 64 hex characters")
	}

	gotHex, err := FileSHA256Hex(path)
	if err != nil {
		return fmt.Errorf("open sidecar: %w", err)
	}
	got, err := hex.DecodeString(gotHex)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return fmt.Errorf("sidecar sha256 mismatch for %s (got %s)", path, gotHex)
	}
	return nil
}
