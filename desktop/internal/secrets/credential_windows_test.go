package secrets

import (
	"crypto/rand"
	"testing"
)

func TestWindowsCredentialRoundTrip(t *testing.T) {
	item := Key("test."+rand.Text(), "Snap-Voxt credential test")
	t.Cleanup(func() {
		if err := item.Delete(); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"", "fixture-one", "fixture-two", ""} {
		if err := item.Set(want); err != nil {
			t.Fatal(err)
		}
		got, err := item.Get()
		if err != nil || got != want {
			t.Fatal("credential round trip failed", err)
		}
	}
}
