package render

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMain(m *testing.M) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("runtime.Caller failed")
	}
	dir := filepath.Join(filepath.Dir(file), "..", "themes")
	if _, errs := LoadThemesDir(dir); len(errs) > 0 {
		panic(errs)
	}
	os.Exit(m.Run())
}
