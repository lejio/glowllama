package ui

import (
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/geneni/glowllama/render"
)

var uiThemesOnce sync.Once

func ensureUITestThemes(t *testing.T) {
	t.Helper()
	uiThemesOnce.Do(func() {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("Caller failed")
		}
		dir := filepath.Join(filepath.Dir(file), "..", "..", "themes")
		if _, errs := render.LoadThemesDir(dir); len(errs) > 0 {
			t.Fatalf("LoadThemesDir: %v", errs)
		}
	})
}
