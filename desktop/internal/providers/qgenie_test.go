//go:build windows || snapvoxt_policytest

package providers

import (
	"github.com/sgl-project/sglang-omni/Voxt/internal/codexauth"

	"context"
	"fmt"
	"github.com/sgl-project/sglang-omni/Voxt/internal/llm"
	"github.com/sgl-project/sglang-omni/Voxt/internal/local"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
)

func TestQGenieTransport(t *testing.T) {
	var target, redirects atomic.Int32
	trap := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirects.Add(1) }))
	defer trap.Close()
	var redirect atomic.Bool
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target.Add(1)
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer private-test-key" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if redirect.Load() {
			http.Redirect(w, r, trap.URL, http.StatusTemporaryRedirect)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer api.Close()
	t.Setenv("SNAP_VOXT_QGENIE_URL", api.URL+"/v1")
	p := settings.Provider{ID: settings.QGenieID, Endpoint: settings.QGenieEndpoint(), Model: "company-text"}
	b, err := NewLLM(p, "private-test-key", api.Client())
	if err != nil {
		t.Fatal(err)
	}
	request := llm.Request{Messages: []llm.Message{{Role: llm.User, Content: "test"}}}
	_, err = b.Chat(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	redirect.Store(true)
	if _, err = b.Chat(context.Background(), request); err == nil {
		t.Fatal("redirect accepted")
	}
	if _, err = b.Models(context.Background()); err == nil {
		t.Fatal("model discovery accepted")
	}
	request.Images = [][]byte{{1, 2}}
	if _, err = b.Chat(context.Background(), request); err == nil {
		t.Fatal("image accepted")
	}
	priorAccount := Account(local.LLM, settings.QGenieID)
	t.Setenv("SNAP_VOXT_QGENIE_URL", trap.URL+"/v1")
	if priorAccount == Account(local.LLM, settings.QGenieID) || priorAccount == "llm.custom" {
		t.Fatal("credential is not endpoint-scoped")
	}
	request.Images = nil
	if _, err = b.Chat(context.Background(), request); err == nil {
		t.Fatal("old client still active")
	}
	if _, err = NewLLM(p, "private-test-key", api.Client()); err == nil {
		t.Fatal("stale address accepted")
	}
	if target.Load() != 2 || redirects.Load() != 0 {
		t.Fatalf("requests: expected original=2 redirect=0, got %d %d", target.Load(), redirects.Load())
	}
}

func TestQGenieCatalogAndExplicitChoice(t *testing.T) {
	oauth := codexauth.NewSession(codexauth.Config{})
	if _, err := oauth.Token(context.Background(), ""); err != codexauth.ErrSignedOut {
		t.Fatal("OAuth credential lookup enabled")
	}
	if _, err := oauth.Login(context.Background(), func(string) error { t.Fatal("OAuth browser opened"); return nil }); err != codexauth.ErrSignedOut {
		t.Fatal("OAuth login enabled")
	}

	for _, url := range []string{"", "http://corp.invalid/v1", "https://key@corp.invalid/v1", "https://corp.invalid/v1?key=x", "https://corp.invalid/../other", "https://corp.invalid/v1#foo"} {
		t.Setenv("SNAP_VOXT_QGENIE_URL", url)
		if len(llm.Presets()) != 0 {
			t.Fatalf("enabled for %q", url)
		}
	}
	t.Setenv("SNAP_VOXT_QGENIE_URL", "https://corp.invalid/v1")
	p := settings.Provider{ID: settings.QGenieID, Endpoint: settings.QGenieEndpoint(), Model: "company-text"}
	if presets := llm.Presets(); len(presets) != 1 || presets[0].ID != settings.QGenieID {
		t.Fatalf("catalog %v", presets)
	}
	for _, id := range []string{"custom", "openai", "codex", "ollama"} {
		if _, err := NewLLM(settings.Provider{ID: id, Endpoint: p.Endpoint}, "key", nil); err == nil {
			t.Fatalf("accepted %s", id)
		}
	}
	if len(SpeechPresets()) != 0 {
		t.Fatal("remote ASR offered")
	}
	if _, err := NewASR(settings.Provider{ID: "openai"}, "key", nil); err == nil {
		t.Fatal("remote ASR active")
	}
	opens := 0
	svc := NewServices(local.NotInstalled{}, func(local.Kind, settings.Provider) string { return "QGenie" }, func(context.Context, settings.Provider) (local.Chat, error) { opens++; return nil, nil }, nil)
	svc.SetReady(local.LLM, []settings.Provider{{ID: "custom"}, p})
	for _, id := range []string{"", "openai", "custom"} {
		if _, _, err := svc.LLM(context.Background(), id); err == nil {
			t.Fatal("automatic model accepted")
		}
	}
	models := svc.Installed(local.LLM)
	if len(models) != 1 || slices.Contains(models[0].Features, "transcribe") {
		t.Fatal(models)
	}
	if _, ok := local.Choose(models, ""); ok {
		t.Fatal("chosen automatically")
	}
	if _, _, err := svc.LLM(context.Background(), settings.QGenieID); err != nil || opens != 1 {
		t.Fatalf("explicit open %d, %v", opens, err)
	}
}
