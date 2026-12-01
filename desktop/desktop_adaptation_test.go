//go:build windows || snapvoxt_policytest

package main

import (
	"strings"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

// The packaged UI still uses the normal app, route controller, settings store
// and view renderer. Exercise the actual navigation and the two helper bindings.
func TestWindowsPackagedSettings(t *testing.T) {
	t.Setenv("VOXT_SNAPDRAGON_MODELS", t.TempDir())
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
