//go:build !windows

package secrets

import (
	"slices"
	"strings"
	"testing"
)

func TestItems(t *testing.T) {
	saved := security
	defer func() { security = saved }()
	var stdin string
	var args []string
	security = func(in string, a ...string) ([]byte, error) {
		stdin, args = in, a
		if a[0] == "find-generic-password" {
			return []byte("sk-fromkeychain\n"), nil
		}
		return nil, nil
	}
	k := Key("llm.deepseek", "Voxt DeepSeek API key")
	if k.Service != "VoxtNew" || k.Account != "llm.deepseek" {
		t.Fatalf("items: %+v", k)
	}
	if err := k.Set(" sk-abc "); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, []string{"-i"}) || !strings.Contains(stdin, `-s "VoxtNew" -a "llm.deepseek" -l "Voxt DeepSeek API key" -w "sk-abc"`) ||
		strings.Contains(strings.Join(args, " "), "sk-abc") {
		t.Errorf("set: args %q stdin %q", args, stdin)
	}
	if err := k.Set(`bad"key`); err == nil {
		t.Error("accepted a quote")
	}
	if got, err := k.Get(); got != "sk-fromkeychain" || err != nil {
		t.Errorf("get: %q %v", got, err)
	}
	k.Set("")
	if args[0] != "delete-generic-password" {
		t.Errorf("empty value deletes: %q", args)
	}
	security = func(string, ...string) ([]byte, error) { return nil, ErrNoKeychain }
	if got, err := k.Get(); got != "" || err != nil {
		t.Errorf("no keychain: %q %v", got, err)
	}
	if err := k.Delete(); err != nil {
		t.Errorf("delete without a keychain: %v", err)
	}
	if Mask("sk-abcdefghijkl") != "sk-…ijkl" || Mask("short") != "•••••" {
		t.Error(Mask("sk-abcdefghijkl"))
	}
}
