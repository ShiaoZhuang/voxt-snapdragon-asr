package omni

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnterpriseTransport(t *testing.T) {
	client := enterpriseClient()
	for _, addr := range []string{"https://example.invalid/v1/audio/transcriptions", "http://localhost:1234/v1/audio/transcriptions", "http://192.0.2.1:1234/v1/audio/transcriptions", "http://user@127.0.0.1:1234/v1/audio/transcriptions", "http://127.0.0.1:1234/anything"} {
		_, err := client.Post(addr, "text/plain", strings.NewReader("fixture"))
		if err == nil || !strings.Contains(err.Error(), "requires the local") {
			t.Fatalf("destination accepted: %s (%v)", addr, err)
		}
	}
	reached := false
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer dest.Close()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+enterpriseToken {
			t.Error("IPC authentication missing")
		}
		http.Redirect(w, r, dest.URL+"/v1/audio/transcriptions", http.StatusTemporaryRedirect)
	}))
	defer local.Close()
	resp, err := client.Post(local.URL+"/v1/audio/transcriptions", "text/plain", strings.NewReader("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 307 || reached {
		t.Fatal("followed redirect")
	}
}
