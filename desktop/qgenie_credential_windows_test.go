package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/llm"
	"github.com/sgl-project/sglang-omni/Voxt/internal/local"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

// Exercise Test and Save separately: the first consumes the text box, whereas
// a newly opened desktop has to read the persisted setup and Windows credential.
func TestQGenieDesktopCredentialLifecycle(t *testing.T) {
	const model = "test-text"
	key := rand.Text()
	root := "/" + rand.Text() + "/v1"
	var requests atomic.Int32
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != root+"/chat/completions" || r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "incorrect endpoint or credential", http.StatusUnauthorized)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer api.Close()
	t.Setenv("SNAP_VOXT_QGENIE_URL", api.URL+root)
	account := settings.QGenieAccount()
	t.Cleanup(func() {
		if err := (keychain{}).Set(account, "", ""); err != nil {
			t.Error(err)
		}
	})
	dir := t.TempDir()
	if !t.Run("test and save", func(t *testing.T) {
		a, _, view := newTestAppIn(t, dir)
		a.remoteHTTP.Store(api.Client())
		a.openProviderDialog(local.LLM, settings.QGenieID)
		a.provDlg.model, a.provDlg.customModel, a.provDlg.key = otherModel(), model, key
		a.testDialog()
		waitFrames(t, view, func() bool { return !a.provDlg.test.running })
		if a.provDlg.test.res.Err != nil || requests.Load() != 1 {
			t.Fatalf("connection test: requests=%d, error=%v", requests.Load(), a.provDlg.test.res.Err)
		}
		a.saveProviderDialog()
		waitFrames(t, view, func() bool { return !a.provDlg.saving })
		if a.provDlg.open || len(a.settings.Get().Providers.LLM) != 1 {
			t.Fatalf("save: %s", a.provDlg.err)
		}
	}) {
		return
	}
	t.Run("reopen, call and remove", func(t *testing.T) {
		a, _, view := newTestAppIn(t, dir)
		a.remoteHTTP.Store(api.Client())
		saved := a.settings.Get().Providers.LLM
		if len(saved) != 1 || saved[0].Model != model {
			t.Fatal("missing saved model after reopening")
		}
		chat, err := a.openRemote(context.Background(), saved[0])
		if err != nil {
			t.Fatal(err)
		}
		_, err = chat.Chat(context.Background(), llm.Request{Messages: []llm.Message{{Role: llm.User, Content: "fixture"}}})
		if err != nil || requests.Load() != 2 {
			t.Fatalf("reopened request: %v, count=%d", err, requests.Load())
		}
		a.openProviderDialog(local.LLM, settings.QGenieID)
		a.removeProvider()
		waitFrames(t, view, func() bool { return !a.provDlg.saving })
		got, err := (keychain{}).Get(account)
		if got != "" || err != nil || len(a.settings.Get().Providers.LLM) != 0 {
			t.Fatal("credential or service survived removal")
		}
		if _, err := a.openRemote(context.Background(), saved[0]); err == nil {
			t.Fatal("removed key still usable")
		}
	})
}
