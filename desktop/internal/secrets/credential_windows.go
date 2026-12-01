package secrets

import (
	"errors"
	"strings"

	"github.com/egoist/mygo"
)

// Each provider keeps its own generic credential under the current Windows user.
func (k Item) Get() (string, error) {
	value, err := mygo.Secrets.Service(k.Service).Get(k.Account)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", nil
	}
	return string(value), err
}
func (k Item) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return k.Delete()
	}
	return mygo.Secrets.Service(k.Service).Set(k.Account, []byte(value))
}
func (k Item) Delete() error {
	err := mygo.Secrets.Service(k.Service).Delete(k.Account)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil
	}
	return err
}
