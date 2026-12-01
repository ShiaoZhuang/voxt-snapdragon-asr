// Package secrets keeps Voxt's secrets (the API keys of the remote
// language models and speech services) in the macOS login Keychain, as
// generic password items of the service "VoxtNew" (an inside name, as the
// data folders), one account per secret: "llm.<provider>",
// "asr.<provider>" (settings.Provider.ID). Secrets never go into the settings, the
// database or the logs.
//
// Who can read them: Set adds the items with /usr/bin/security and no
// access list, so they trust that tool, and any process of the user can
// read a key with no prompt (security find-generic-password -s VoxtNew
// -a <account> -w), as it could a key in a config file. Making Voxt the
// only app trusted (SecItemAdd with an access list) needs a signature
// that stays the same: an ad hoc build would be asked again after every
// rebuild.
//
// It is Auralink's (@748cf55), which runs /usr/bin/security as
// AudioSmith's hub does (hub/token.go, without the Hugging Face token). Every
// function may block: call them off the main thread. Windows uses the current user’s Credential Manager. Other platforms without a
// secure store return ErrNoKeychain when saving.
//
// Imports: nothing internal.
package secrets

import (
	"errors"

	"strings"
	"unicode/utf8"
)

// Service is the Keychain service of Voxt's secrets.
const Service = "VoxtNew"

// ErrNoKeychain is returned off macOS, where there is no Keychain to use.
var ErrNoKeychain = errors.New("no keychain on this system")

// Item is a generic password item of the login keychain (or of the
// keychain file File, for tests). Label is what Keychain Access shows; ""
// uses "Voxt <account>".
type Item struct{ Service, Account, Label, File string }

// Key is the Keychain item of a remote service's key, by its account
// (providers.Account: "llm.deepseek", "asr.doubao"):
// Key("llm.deepseek", "Voxt DeepSeek API key").
func Key(account, label string) Item {
	return Item{Service: Service, Account: account, Label: label}
}

// Clean drops every whitespace character of a pasted key: keys hold none,
// and a copy from wrapped text puts a space or a line break where it
// wrapped. inner counts those dropped between the key's first and last
// characters, which TrimSpace alone keeps.
func Clean(s string) (key string, inner int) {
	key = strings.Join(strings.Fields(s), "")
	return key, utf8.RuneCountInString(strings.TrimSpace(s)) - utf8.RuneCountInString(key)
}

// Mask shows a secret without giving it away: "sk-…wxyz".
func Mask(s string) string {
	if len(s) <= 8 {
		return strings.Repeat("•", len(s))
	}
	return s[:3] + "…" + s[len(s)-4:]
}
