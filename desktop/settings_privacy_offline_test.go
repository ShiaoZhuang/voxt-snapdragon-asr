//go:build windows || snapvoxt_policytest

package main

import "testing"

func TestRC2DesktopPrivacyControls(t *testing.T) {
	a, _, tt := newTestApp(t)
	openPrivacy(t, a, tt)
	if !has(tt, "Save text history on this device") || has(tt, "Send a screenshot") || has(tt, "Keep recordings") || has(tt, "Write text to the log") {
		t.Fatalf("privacy controls: %q", firstTexts(tt))
	}
	if err := tt.ClickControl("Save text history on this device"); err != nil {
		t.Fatal(err)
	}
	frames(tt)
	if !a.settings.Get().Privacy.KeepHistory || a.settings.Get().Privacy.KeepAudio {
		t.Fatal("text history opt-in")
	}
	a.showHistorySettings()
	frames(tt)
	if !has(tt, "Dictation history contains text only") || has(tt, "Export recordings") {
		t.Fatalf("history controls: %q", firstTexts(tt))
	}
}

func TestRC2ManualDictionaryControls(t *testing.T) {
	_, tt := dictTester(t)
	if !has(tt, "Aliases are replaced on this device") || has(tt, "Learn from my corrections") || has(tt, "Scan history") || has(tt, "Glossary for the language model") {
		t.Fatalf("dictionary controls: %q", firstTexts(tt))
	}
	if _, ok := tt.Find("Add term"); !ok {
		t.Fatal("manual term editor unavailable")
	}
}
