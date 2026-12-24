// Package config resolves and stores the OpenProject host and API token.
//
// The token lives in the OS keychain (macOS Keychain, Windows Credential
// Manager, Secret Service on Linux). A plain-text file is used only when the
// user asks for it, because the keychain can be locked, e.g. over SSH on macOS.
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
	keyringService = "opj"

	EnvHost  = "OPENPROJECT_HOST"
	EnvToken = "OPENPROJECT_TOKEN"
)

type file struct {
	Host  string `json:"host"`
	Token string `json:"token,omitempty"`
}

// Credentials is a resolved host and token, plus where the token came from.
type Credentials struct {
	Host   string
	Token  string
	Source string
}

// Path returns the location of the config file.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "opj", "config.json"), nil
}

// NormalizeHost returns the base URL of an instance. Plain HTTP is accepted only
// for loopback hosts, because the token travels in every request.
func NormalizeHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("host is empty")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("invalid host %q", raw)
	}
	switch h := u.Hostname(); {
	case u.Scheme == "https":
	case u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1" || h == "::1"):
	default:
		return "", fmt.Errorf("host %q must use https", raw)
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

func read() (file, error) {
	var f file
	p, err := Path()
	if err != nil {
		return f, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, fmt.Errorf("parse %s: %w", p, err)
	}
	return f, nil
}

// Load resolves credentials. Environment variables win over stored values.
func Load() (Credentials, error) {
	f, err := read()
	if err != nil {
		return Credentials{}, err
	}
	host := os.Getenv(EnvHost)
	if host == "" {
		host = f.Host
	}
	if host == "" {
		return Credentials{}, fmt.Errorf("not logged in: run `opj login` or set %s and %s", EnvHost, EnvToken)
	}
	if host, err = NormalizeHost(host); err != nil {
		return Credentials{}, err
	}
	if t := os.Getenv(EnvToken); t != "" {
		return Credentials{Host: host, Token: t, Source: "environment"}, nil
	}
	// A stored token is only ever sent to the host it was saved for.
	if f.Token != "" && f.Host == host {
		return Credentials{Host: host, Token: f.Token, Source: "config file"}, nil
	}
	t, err := keyring.Get(keyringService, host)
	if errors.Is(err, keyring.ErrNotFound) {
		return Credentials{}, fmt.Errorf("no token for %s: run `opj login`", host)
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("read keychain: %w (set %s, or use `opj login --insecure-storage`)", err, EnvToken)
	}
	return Credentials{Host: host, Token: t, Source: "keychain"}, nil
}

// Save stores credentials for later runs. host must already be normalized.
func Save(host, token string, insecure bool) error {
	f := file{Host: host}
	if insecure {
		f.Token = token
	} else if err := keyring.Set(keyringService, host, token); err != nil {
		return fmt.Errorf("write keychain: %w (use --insecure-storage to store the token in a file)", err)
	}
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	// Remove first so that a new file always gets the restrictive mode.
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// Delete removes the stored token and config file.
func Delete() error {
	f, err := read()
	if err != nil {
		return err
	}
	if f.Host != "" && f.Token == "" {
		if err := keyring.Delete(keyringService, f.Host); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("delete from keychain: %w", err)
		}
	}
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
