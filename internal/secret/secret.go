// Package secret stores the API key in the OS keychain,
// falling back to a 0600 file.
package secret

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/livetheoogway/aisha/internal/config"
)

const (
	service = "aisha"
	user    = "api_key"
)

// APIKey resolves the key: env, then keychain, then file.
func APIKey() string {
	for _, e := range []string{"AISHA_API_KEY", "OPENAI_API_KEY"} {
		if v := os.Getenv(e); v != "" {
			return v
		}
	}
	if os.Getenv("AISHA_NO_KEYCHAIN") == "" {
		if v, err := keyring.Get(service, user); err == nil {
			return v
		}
	}
	b, _ := os.ReadFile(file())
	return strings.TrimSpace(string(b))
}

// Store saves the key. Returns where it was stored.
func Store(key string) (string, error) {
	if os.Getenv("AISHA_NO_KEYCHAIN") == "" {
		if err := keyring.Set(service, user, key); err == nil {
			_ = os.Remove(file())
			return "OS keychain", nil
		}
	}
	if err := os.MkdirAll(config.Dir(), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(file(), []byte(key+"\n"), 0o600); err != nil {
		return "", err
	}
	return file(), nil
}

// Delete removes the stored key everywhere.
func Delete() error {
	var err error
	if os.Getenv("AISHA_NO_KEYCHAIN") == "" {
		err = keyring.Delete(service, user)
	}
	if errors.Is(err, keyring.ErrNotFound) {
		err = nil
	}
	if e := os.Remove(file()); e != nil && !os.IsNotExist(e) {
		return e
	}
	return err
}

func file() string { return filepath.Join(config.Dir(), "credentials") }
