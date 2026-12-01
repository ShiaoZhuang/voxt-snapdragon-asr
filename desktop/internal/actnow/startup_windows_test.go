package actnow

import (
	"testing"
	"time"

	"github.com/hehehai/actnowkit/family"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

// Both Open and Manifest used to walk from the Windows test executable to
// its volume root forever while looking for a macOS application bundle.
func TestWindowsStandaloneFamilyStartup(t *testing.T) {
	dir := family.Dir{Root: t.TempDir()}
	done := make(chan bool, 1)
	go func() {
		prefs := settings.Defaults()
		fam := Open(Config{Dir: dir}, prefs)
		defer fam.Close()
		m := fam.Manifest(prefs)
		done <- fam.BundleID() == DevBundleID && m.Path == ""
	}()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("expected a standalone family manifest")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("family startup or manifest discovery did not return on Windows")
	}
}
