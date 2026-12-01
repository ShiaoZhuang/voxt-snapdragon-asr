//go:build windows || snapvoxt_policytest

package settings

import (
	"context"
	"testing"
)

func TestRC2OfflinePrivacyMigrationAndUpdate(t *testing.T) {
	const priv = `"privacy":{"keepHistory":true,"keepAudio":true,"logText":true,"sendWindow":true,"sendClipboardImage":true,"historyAccess":true},"dictionary":{"enabled":true,"learn":true,"notes":"user notes","speechContext":"user context"},"features":{"transcribe":{"enhance":true},"meeting":{"mode":"subtitles"}}`
	for _, doc := range []string{"", "{" + priv + "}", `{"version":6,` + priv + "}"} {
		ctx := context.Background()
		docs := &memDocs{}
		if doc != "" {
			if err := docs.Put(ctx, Key, []byte(doc)); err != nil {
				t.Fatal(err)
			}
		}
		s, err := Open(ctx, docs, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := s.Get()
		if got.Privacy != (Privacy{}) || got.Features.Transcribe.Enhance || got.Dictionary.Learn || !got.Features.Meeting.NoAutoSummary || got.Features.Meeting.Mode != "recording" {
			t.Fatalf("unsafe fresh/legacy preferences: %+v", got.Privacy)
		}
		if doc != "" && (got.Dictionary.Notes != "user notes" || got.Dictionary.SpeechContext != "user context" || !got.Dictionary.Enabled) {
			t.Fatal("legacy user dictionary changed")
		}
		if err := s.Update(ctx, func(s *Settings) {
			s.Privacy = Privacy{KeepHistory: true, KeepAudio: true, LogText: true, SendWindow: true, SendClipboardImage: true, SendClipboardImageWithSelection: true, HistoryAccess: true, HistorySelection: true}
			s.Features.Transcribe.Enhance, s.Dictionary.Learn, s.Dictionary.Glossary = true, true, true
		}); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(ctx, docs, nil)
		if err != nil {
			t.Fatal(err)
		}
		got = reopened.Get()
		if got.Privacy != (Privacy{KeepHistory: true}) || got.Features.Transcribe.Enhance || got.Dictionary.Glossary || got.Dictionary.Learn || !got.Features.IsHidden(HideAppEnhancement) {
			t.Fatalf("unexpected reopened settings: %+v", got.Privacy)
		}
	}
}
