//go:build windows

package main

import (
	"strings"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
)

func TestSnapWindowsAboutAndLinks(t *testing.T) {
	a, _, view := newTestApp(t)
	view.SetSize(windowWidth, 2000)
	a.navigate("/settings/about")
	frames(view)
	text := strings.Join(view.Texts(), "\n")
	for _, want := range []string{"Snap-Voxt", "app/NOTICE"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	for _, unavailable := range []string{"Report a bug", "Save a diagnostic bundle", "GitHub"} {
		if strings.Contains(text, unavailable) {
			t.Errorf("online action exposed: %s", unavailable)
		}
	}
	state := buildSettingsAboutViewState(i18n.CurrentTranslator(), settingsAboutStateInput{Version: "1.5.3", Announced: "1.5.3"})
	if state.Rows[0].Title != "Snap-Voxt" || state.Rows[0].Value != "1.5.3" || state.WhatsNew != "" {
		t.Fatalf("about %+v", state)
	}
	for _, url := range []string{"https://github.com", "file:///C:/Windows/notepad.exe", "ms-settings:privacy-microphone?target=anything", "voxtnew://settings"} {
		if allowWindowsExternalURL(url) {
			t.Errorf("unexpected URL allowed %s", url)
		}
	}
	if !allowWindowsExternalURL("ms-settings:privacy-microphone") {
		t.Fatal("microphone settings blocked")
	}
}
