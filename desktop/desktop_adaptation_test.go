//go:build windows || snapvoxt_policytest

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

// The packaged UI still uses the normal app, route controller, settings store
// and view renderer. Exercise the actual navigation and the two helper bindings.
func TestWindowsPackagedSettings(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("VOXT_SNAPDRAGON_MODELS", t.TempDir())
	modelDir := filepath.Join(root, "Snap-Voxt", "models")
	a, _, tt := newTestApp(t)
	tt.SetSize(windowWidth, 1600)
	for _, page := range []struct {
		route, want string
		absent      []string
	}{
		{"/settings/models", "Qwen3-ASR 1.7B Q8_0 + DFlash Q4_0", []string{"Hugging Face", "On this Mac", "Whisper", "System dictation", "Download"}},
		{"/settings/permissions", "Open microphone settings", []string{"Accessibility", "System audio recording", "Speech Recognition"}},
		{"/settings/shortcuts", "Dictation shortcut", []string{"Right ⌥", "Accessibility", "Middle mouse"}},
		{"/settings/general", "Keep running when the window closes", []string{"Show in the Dock", "Show in the menu bar", "Open at login"}},
		{"/settings/audio", "Microphones", []string{"Recognise the whole recording again", "Mute system audio while recording", "Upload size limit"}},
	} {
		a.navigate(page.route)
		frames(tt)
		text := strings.Join(tt.Texts(), "\n")
		if !strings.Contains(text, page.want) {
			t.Errorf("%s missing %q: %s", page.route, page.want, text)
		}
		for _, old := range page.absent {
			if strings.Contains(text, old) {
				t.Errorf("%s exposes %q", page.route, old)
			}
		}
	}
	a.navigate("/settings/storage")
	frames(tt)
	if !has(tt, modelDir) || !has(tt, "Model folder") || !has(tt, "0 B") || has(tt, "Back up models with Time Machine") {
		t.Fatalf("missing model directory on Storage: %v", tt.Texts())
	}
	oldOpen := openStoragePath
	t.Cleanup(func() { openStoragePath = oldOpen })
	var opened string
	openStoragePath = func(path string) error { opened = path; return nil }
	if err := tt.ClickControl("Open model folder"); err != nil {
		t.Fatal(err)
	}
	frames(tt)
	if info, err := os.Stat(opened); opened != modelDir || err != nil || !info.IsDir() {
		t.Fatalf("opened %q; expected directory %q: %v", opened, modelDir, err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "mmproj.gguf"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	a.storageInvalidated()
	frames(tt)
	if !has(tt, "7 B") || !has(tt, modelDir) {
		t.Fatalf("partial model on Storage: %v", tt.Texts())
	}

	a.navigate("/transcribe")
	a.setWindowsDictationShortcut("Control+Option+Space")
	keys := a.lib.settings.Get().Features.Transcribe.Hotkeys
	if len(keys) != 1 || keys[0].Keys != "Control+Option+Space" || keys[0].Trigger != settings.TriggerTap {
		t.Fatalf("saved bindings %+v", keys)
	}
	a.setWindowsDictationShortcut("RightOption")
	if a.lib.settings.Get().Features.Transcribe.Hotkeys[0] != keys[0] {
		t.Fatal("unsupported binding replaced a working shortcut")
	}
	a.openOnboarding()
	if !a.ob.open || a.ob.step != obTranscribe {
		t.Fatal("manual setup did not open the local dictation test")
	}
	a.closeOnboarding()
	a.prefs.Setup.Done, a.prefs.Setup.OpeningShown = false, false
	a.startOpening()
	a.maybeOnboard()
	if !a.openingStarted.IsZero() || a.ob.open {
		t.Fatal("first use blocked the main window")
	}
}

// Run the real bootstrap in a subprocess so backend and helper environment
// changes cannot leak into the rest of the UI tests.
func TestWindowsProfileModelDirectory(t *testing.T) {
	if os.Getenv("SNAP_VOXT_TEST_PROFILE_CHILD") == "1" {
		bin := filepath.Join(os.Getenv("APPDATA"), "relocated", "bin")
		if err := useSnapdragonProfile(bin); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(os.Getenv("APPDATA"), "Snap-Voxt", "models")
		if dir := os.Getenv("VOXT_SNAPDRAGON_MODELS"); dir != want {
			t.Fatalf("profile models=%q, want %q", dir, want)
		}
		if runtime := os.Getenv("VOXTNEW_OMNI_RUNTIME"); runtime != filepath.Join(bin, "backend", "qwen3_asr_server.exe") {
			t.Fatal(runtime)
		}
		t.Setenv("APPDATA", "")
		if err := useSnapdragonProfile(bin); err == nil {
			t.Fatal("accepted an unresolved model directory")
		}
		return
	}
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("VOXT_SNAPDRAGON_MODELS", t.TempDir())
	t.Setenv("SNAP_VOXT_TEST_PROFILE_CHILD", "1")
	child := exec.Command(os.Args[0], "-test.run=^TestWindowsProfileModelDirectory$")
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
