// Package config resolves the Mantis URL and API token.
//
// The URL lives in a plain JSON file. The token lives in the operating system's
// credential store (Windows Credential Manager, macOS Keychain, or the Secret
// Service on Linux), keyed by URL so that a token is never sent to a different
// server than the one it was saved for.
package config

import (
	"errors"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	// appName names the config directory and the credential store entry.
	appName = "mantis-cli"

	// EnvURL and EnvToken override the stored values.
	EnvURL   = "MANTIS_URL"
	EnvToken = "MANTIS_TOKEN"
)

type file struct {
	URL string `json:"url"`
}

// Path returns the location of the config file.
func Path() (string, error) { return kit.ConfigPath(appName) }

// NormalizeURL validates a Mantis base URL.
func NormalizeURL(raw string) (string, error) { return kit.NormalizeURL(raw, "/api/rest") }

// URL resolves the server address: flag, then environment, then config file.
func URL(flag string) (string, error) {
	raw := flag
	if raw == "" {
		raw = os.Getenv(EnvURL)
	}
	if raw == "" {
		var f file
		if err := kit.ReadConfig(appName, &f); err != nil {
			return "", err
		}
		raw = f.URL
	}
	if raw == "" {
		return "", errors.New("no Mantis URL: run 'mantis login --url https://...' or set " + EnvURL)
	}
	return NormalizeURL(raw)
}

// Token resolves the API token for a server: environment, then credential store.
func Token(serverURL string) (string, error) {
	if t := strings.TrimSpace(os.Getenv(EnvToken)); t != "" {
		return t, nil
	}
	t, err := keyring.Get(appName, serverURL)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", fmt.Errorf("no API token for %s: run 'mantis login' or set %s", serverURL, EnvToken)
	}
	if err != nil {
		return "", fmt.Errorf("cannot read the credential store (set %s instead): %w", EnvToken, err)
	}
	return t, nil
}

// Save stores the URL in the config file and the token in the credential store.
func Save(serverURL, token string) error {
	if err := keyring.Set(appName, serverURL, token); err != nil {
		return fmt.Errorf("cannot write to the credential store (use %s instead): %w", EnvToken, err)
	}
	return kit.WriteConfig(appName, file{URL: serverURL})
}

// Forget removes the stored token for a server.
func Forget(serverURL string) error { return kit.DeleteSecret(appName, serverURL) }
