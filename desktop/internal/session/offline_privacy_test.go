//go:build windows || snapvoxt_policytest

package session

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/store"

	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

func TestRC2DictationPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		history, fail, cancel bool
	}{
		{name: "fresh"}, {name: "text history", history: true}, {name: "recognition failure", history: true, fail: true}, {name: "cancelled", history: true, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const secret = "confidential phrase"
			f := &fakeFile{text: "aura link " + secret, hang: tc.cancel}
			if tc.fail {
				f.err = errors.New(secret)
			}
			model := &fakeLLM{text: "unexpected"}
			h := newHarness(t, f, model, func(c *Config, s *settings.Settings) {
				s.Privacy = settings.Privacy{KeepHistory: tc.history, KeepAudio: true, LogText: true, SendWindow: true, SendClipboardImage: true}
				s.Features.Transcribe.Enhance = true
				s.Dictionary.SpeechContext = secret
				c.Window = func(context.Context, int) ([]byte, error) { t.Error("screenshot read"); return nil, nil }
				c.ClipboardImage = func(context.Context) ([]byte, error) { t.Error("clipboard read"); return nil, nil }
			})
			id := h.start()
			h.speak(id, 5)
			if tc.cancel {
				h.rec.waitFor(t, "file recognition", func(s Snapshot) bool { return s.State == Recognizing })
				h.m.Cancel(id)
			}
			end := h.rec.wait(t)
			if len(model.requests()) != 0 || h.logged(secret) || end.Recording {
				t.Fatal("LLM request, content logging, or retained audio")
			}
			if !tc.cancel && !tc.fail && end.Result != "VoxtNew "+secret {
				t.Fatalf("manual alias: %q", end.Result)
			}
			f.mu.Lock()
			prompt := f.prompt
			f.mu.Unlock()
			if prompt != "" {
				t.Fatalf("ASR received context %q", prompt)
			}
			es := h.hist.all()
			if (len(es) != 0) != tc.history {
				t.Fatalf("history count %d", len(es))
			}
			for _, e := range es {
				if e.Audio != "" || !e.AudioUntil.IsZero() {
					t.Fatalf("retained retry WAV: %+v", e)
				}
			}
			files, err := os.ReadDir(h.hist.dir)
			if err != nil || len(files) != 0 {
				t.Fatalf("recordings on disk %v: %v", files, err)
			}
		})
	}
}

func TestRC2RewriteTextOnly(t *testing.T) {
	model := &fakeLLM{text: "A revised message."}
	h := newHarness(t, nil, model, func(c *Config, s *settings.Settings) {
		s.Privacy.SendWindow, s.Privacy.SendClipboardImage = true, true
		c.Window = func(context.Context, int) ([]byte, error) { t.Error("screenshot read"); return nil, nil }
		c.ClipboardImage = func(context.Context) ([]byte, error) { t.Error("clipboard read"); return nil, nil }
	})
	_, err := h.m.Start(StartRequest{Kind: store.KindRewrite, Box: true, Target: slack, Text: &TextInput{Raw: "rewrite", Selection: "explicit text"}, Images: [][]byte{[]byte("image")}})
	if err != nil {
		t.Fatal(err)
	}
	end := h.rec.wait(t)
	reqs := model.requests()
	if end.State != Done || end.ImageHint != "" || len(reqs) != 1 || len(reqs[0].Images) > 0 || reqs[0].ImagesRequired {
		t.Fatalf("unexpected Rewrite request: state=%s hint=%q requests=%d", end.State, end.ImageHint, len(reqs))
	}
}
