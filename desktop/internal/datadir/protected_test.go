package datadir

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/store/sqlitestore"
)

// Exercise the same protected tree on all hosts. A Windows runner also checks
// the per-user path resolver separately in voxt/portable/paths.
func TestWindowsFixedModelsProfileLifecycle(t *testing.T) {
	ctx := context.Background()
	home := filepath.Join(t.TempDir(), "Snap-Voxt")
	models := filepath.Join(home, "models")
	p, err := protect(models)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := "fixed model contents"
	write(t, home, map[string]string{"models/final/model.gguf": fingerprint, "dict.txt": "words"})
	openDB(t, home)
	external := t.TempDir()
	copyProfile := func(from, to string) {
		t.Helper()
		skip, err := p.MoveSkip(from, to, true)
		if err != nil {
			t.Fatal(err)
		}
		n, err := TreeSize(ctx, from, skip)
		if err != nil || n != 5 {
			t.Fatalf("move size = %d, %v", n, err)
		}
		if err := CopyTree(ctx, from, to, skip, func(_, total int64) {
			if total != 5 {
				t.Fatalf("copy progress includes models: %d", total)
			}
		}); err != nil {
			t.Fatal(err)
		}
		if err := WriteJSON(filepath.Join(home, MoveFile), PendingMove{From: from, To: to}); err != nil {
			t.Fatal(err)
		}
	}
	restart := func(want string) {
		t.Helper()
		got, err := resolve(home, p)
		if err != nil || got != want {
			t.Fatalf("profile %s, %v; want %s", got, err, want)
		}
		b, err := os.ReadFile(filepath.Join(models, "final", "model.gguf"))
		if err != nil || string(b) != fingerprint {
			t.Fatalf("model changed across restart: %q, %v", b, err)
		}
	}
	copyProfile(home, external)
	restart(external)
	if _, err := os.Stat(filepath.Join(external, "models")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("models copied: %v", err)
	}
	if err := p.Remove(home, true); err != nil {
		t.Fatal(err)
	}
	restart(external)
	// A previous profile may already have a folder with exactly this name.
	write(t, external, map[string]string{"models/final/model.gguf": "old unrelated copy"})
	copyProfile(external, home)
	restart(home)
	if b, err := os.ReadFile(filepath.Join(home, "dict.txt")); err != nil || string(b) != "words" {
		t.Fatal("profile missing after return")
	}
	if err := WriteJSON(filepath.Join(home, ResetFile), PendingReset{Everything: true, Also: []string{models, filepath.Join(models, "final")}}); err != nil {
		t.Fatal(err)
	}
	restart(home)
	if _, err := os.Stat(filepath.Join(home, sqlitestore.FileName)); !os.IsNotExist(err) {
		t.Fatal("profile database remains after reset")
	}
	if _, err := os.Stat(external); !os.IsNotExist(err) {
		t.Fatal("previous external profile remains")
	}
}

func TestWindowsFixedModelsRollbackAndOldLocations(t *testing.T) {
	home := t.TempDir()
	models := filepath.Join(home, "models")
	p, err := protect(models)
	if err != nil {
		t.Fatal(err)
	}
	write(t, models, map[string]string{"file.gguf": "original"})
	old := t.TempDir()
	write(t, old, map[string]string{sqlitestore.FileName: "broken SQLite"})
	if err := WriteJSON(filepath.Join(home, LocationFile), Location{Dir: old}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{home, models, filepath.Join(models, "new-profile")} {
		if err := WriteJSON(filepath.Join(home, MoveFile), PendingMove{From: old, To: target}); err != nil {
			t.Fatal(err)
		}
		got, err := resolve(home, p)
		if err != nil || got != old || ReadLocation(home).Failed == "" {
			t.Fatalf("rollback: %s, %v", got, err)
		}
		if b, err := os.ReadFile(filepath.Join(models, "file.gguf")); err != nil || string(b) != "original" {
			t.Fatal("model changed during rollback")
		}
		if _, err := os.Stat(filepath.Join(old, sqlitestore.FileName)); err != nil {
			t.Fatal("source profile lost")
		}
	}
	if err := WriteJSON(filepath.Join(home, LocationFile), Location{Dir: models}); err != nil {
		t.Fatal(err)
	}
	if _, err := resolve(home, p); err == nil {
		t.Fatal("legacy location opened a model as user profile")
	}
}

func TestWindowsFixedModelsHardLink(t *testing.T) {
	root := t.TempDir()
	model, legacy, data := filepath.Join(root, "model.gguf"), filepath.Join(root, "old-profile-copy"), filepath.Join(root, "source")
	write(t, root, map[string]string{"model.gguf": "fixed", "source": "new"})
	if err := os.Link(model, legacy); err != nil {
		t.Skipf("hard links unavailable on test volume: %v", err)
	}
	if _, err := CopyVerified(data, legacy); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(model)
	if err != nil || string(b) != "fixed" {
		t.Fatalf("hard-linked model overwritten: %q, %v", b, err)
	}
}
