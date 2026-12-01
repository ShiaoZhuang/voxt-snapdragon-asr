package paths

import (
	"path/filepath"
	"testing"
)

func TestWindowsModelLocation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("VOXT_SNAPDRAGON_MODELS", t.TempDir())
	got, err := Models()
	if err != nil || got != filepath.Join(root, "Snap-Voxt", "models") {
		t.Fatalf("location %q, %v", got, err)
	}
	t.Setenv("APPDATA", "")
	if _, err := Models(); err == nil {
		t.Fatal("accepted a missing APPDATA")
	}
}
