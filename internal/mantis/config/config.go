// Package config resolves the Mantis URL and API token.
//
// The URL lives in a plain JSON file. The token lives in the operating system's
// credential store (Windows Credential Manager, macOS Keychain, or the Secret
// Service on Linux), keyed by URL so that a token is never sent to a different
// server than the one it was saved for.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "mantis-cli"

	// EnvURL and EnvToken override the stored values.
	EnvURL   = "MANTIS_URL"
	EnvToken = "MANTIS_TOKEN"
)

type file struct {
	URL string `json:"url"`
}

// Path returns the location of the config file.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mantis-cli", "config.json"), nil
}

func load() (file, error) {
	var f file
	path, err := Path()
	if err != nil {
		return f, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("invalid config file %s: %w", path, err)
	}
	return f, nil
}

// NormalizeURL validates a Mantis base URL. Plain HTTP is accepted only for the
// local machine, because the token is sent with every request.
func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid URL %q: expected something like https://mantis.example.com", raw)
	}
	host := u.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", fmt.Errorf("refusing %q: the URL must use https", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid URL %q: no credentials, query or fragment allowed", raw)
	}
	path := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/api/rest")
	return u.Scheme + "://" + u.Host + path, nil
}

// URL resolves the server address: flag, then environment, then config file.
func URL(flag string) (string, error) {
	raw := flag
	if raw == "" {
		raw = os.Getenv(EnvURL)
	}
	if raw == "" {
		f, err := load()
		if err != nil {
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
	t, err := keyring.Get(keyringService, serverURL)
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
	if err := keyring.Set(keyringService, serverURL, token); err != nil {
		return fmt.Errorf("cannot write to the credential store (use %s instead): %w", EnvToken, err)
	}
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file{URL: serverURL}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// Forget removes the stored token for a server.
func Forget(serverURL string) error {
	err := keyring.Delete(keyringService, serverURL)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
