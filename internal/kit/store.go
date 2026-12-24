package kit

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

// NormalizeURL validates the base URL of a server. A missing scheme means
// https. Plain HTTP is accepted only for the local machine, because the token
// is sent with every request. apiPath is trimmed if the user included it.
func NormalizeURL(raw, apiPath string) (string, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid URL %q: expected something like https://tracker.example.com", raw)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u)) {
		return "", fmt.Errorf("refusing %q: the URL must use https", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid URL %q: no credentials, query or fragment allowed", raw)
	}
	path := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), apiPath)
	return u.Scheme + "://" + u.Host + path, nil
}

func isLoopback(u *url.URL) bool {
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// ConfigPath is the config file of one command.
func ConfigPath(app string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, app, "config.json"), nil
}

// ReadConfig fills v from the config file. A missing file leaves v unchanged.
func ReadConfig(app string, v any) error {
	path, err := ConfigPath(app)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("invalid config file %s: %w", path, err)
	}
	return nil
}

// WriteConfig replaces the config file, readable by the current user only.
func WriteConfig(app string, v any) error {
	path, err := ConfigPath(app)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	// Remove first so that a new file always gets the restrictive mode.
	if err := RemoveConfig(app); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// RemoveConfig deletes the config file if there is one.
func RemoveConfig(app string) error {
	path, err := ConfigPath(app)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// DeleteSecret removes a stored token. A token that is not there is not an error.
func DeleteSecret(service, server string) error {
	err := keyring.Delete(service, server)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
