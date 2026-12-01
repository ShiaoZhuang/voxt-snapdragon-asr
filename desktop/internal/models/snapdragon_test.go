package models

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	fammodels "github.com/hehehai/actnowkit/models"
)

func TestSnapdragonReadOnlyCatalogue(t *testing.T) {
	appData, stale := t.TempDir(), t.TempDir()
	t.Setenv("APPDATA", appData)
	t.Setenv("VOXT_SNAPDRAGON_MODELS", stale)
	dir := filepath.Join(appData, "Snap-Voxt", "models")
	for _, name := range packagedFiles {
		if err := os.WriteFile(filepath.Join(stale, name), []byte("wrong location"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// An uncreated Hub path also catches accidentally touching the family library.
	hub := filepath.Join(t.TempDir(), "unused-hub")
	manager := Open(Options{Store: &fammodels.Store{Hub: hub}})
	defer manager.Close()
	if manager.Hub() != dir || manager.Installed(ASRAccurate) {
		t.Fatalf("missing folder: hub=%q installed=%t", manager.Hub(), manager.Installed(ASRAccurate))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	list := manager.Catalog()
	if len(list) != 2 || list[0].ID != ASRAccurate || list[0].Runtime != Omni || list[0].Draft != ASRAccurateDraft || list[1].Kind != Draft || len(list[0].Needs) != 0 {
		t.Fatalf("catalogue: %+v", list)
	}
	for _, file := range []string{"target.gguf", "mmproj.gguf"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manager.Refresh()
	if manager.Installed(ASRAccurate) || manager.Dir(ASRAccurate) != "" {
		t.Fatal("incomplete bundle is installed")
	}
	if usage, err := manager.Usage(); err != nil || usage.Mine != 14 || usage.Shared != 0 || manager.Hub() != dir {
		t.Fatalf("incomplete bundle usage %+v, %v, hub %q", usage, err, manager.Hub())
	}
	for _, id := range []string{ASRAccurate, ASRAccurateDraft, ASRFast, VADSilero} {
		if err := manager.Download(id); !errors.Is(err, errPackageManaged) {
			t.Fatalf("download %s: %v", id, err)
		}
		if _, err := manager.Delete(t.Context(), id, fammodels.AllApps); !errors.Is(err, errPackageManaged) {
			t.Fatalf("delete %s: %v", id, err)
		}
	}
	draft := filepath.Join(dir, "draft-4.gguf")
	if err := os.WriteFile(draft, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	manager.Refresh()
	for _, m := range list {
		if !manager.Installed(m.ID) || manager.Dir(m.ID) != dir {
			t.Fatal(m.ID)
		}
	}
	if err := manager.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n, b, err := manager.Import(t.Context(), true); n != 0 || b != 0 || err != nil {
		t.Fatalf("import: %d %d %v", n, b, err)
	}
	commit := func() error { t.Fatal("moved the bundled model"); return nil }
	if err := manager.MoveTo(t.Context(), t.TempDir(), true, commit); !errors.Is(err, errPackageManaged) {
		t.Fatal(err)
	}
	if err := manager.Gather(t.Context(), true, nil, commit); !errors.Is(err, errPackageManaged) {
		t.Fatal(err)
	}
	if _, err := os.Stat(hub); !os.IsNotExist(err) {
		t.Fatalf("touched the Hub: %v", err)
	}
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	manager.Refresh()
	if manager.Installed(ASRAccurate) || manager.Dir(ASRAccurateDraft) != "" {
		t.Fatal("stale bundle status")
	}
}
