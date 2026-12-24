// Package config resolves and stores the OpenProject host and API token.
//
// The token lives in the OS keychain (macOS Keychain, Windows Credential
// Manager, Secret Service on Linux). A plain-text file is used only when the
// user asks for it, because the keychain can be locked, e.g. over SSH on macOS.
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
	appName = "opj"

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
func Path() (string, error) { return kit.ConfigPath(appName) }

// NormalizeHost returns the base URL of an instance.
func NormalizeHost(raw string) (string, error) { return kit.NormalizeURL(raw, "/api/v3") }

func read() (file, error) {
	var f file
	err := kit.ReadConfig(appName, &f)
	return f, err
}

// Load resolves credentials: the URL flag, then environment variables, then
// stored values.
func Load(urlFlag string) (Credentials, error) {
	f, err := read()
	if err != nil {
		return Credentials{}, err
	}
	host := urlFlag
	if host == "" {
		host = os.Getenv(EnvHost)
	}
	if host == "" {
		host = f.Host
	}
	if host == "" {
		return Credentials{}, fmt.Errorf("not logged in: run `opj login` or set %s and %s", EnvHost, EnvToken)
	}
	if host, err = NormalizeHost(host); err != nil {
		return Credentials{}, err
	}
	if t := strings.TrimSpace(os.Getenv(EnvToken)); t != "" {
		return Credentials{Host: host, Token: t, Source: "environment"}, nil
	}
	// A stored token is only ever sent to the host it was saved for.
	if f.Token != "" && f.Host == host {
		return Credentials{Host: host, Token: f.Token, Source: "config file"}, nil
	}
	t, err := keyring.Get(appName, host)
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
	} else if err := keyring.Set(appName, host, token); err != nil {
		return fmt.Errorf("write keychain: %w (use --insecure-storage to store the token in a file)", err)
	}
	return kit.WriteConfig(appName, f)
}

// Delete removes the stored token and config file. warning is set when the
// config file is gone but the keychain could not be cleared of an older token.
func Delete(urlFlag string) (warning string, err error) {
	f, err := read()
	if err != nil {
		return "", err
	}
	// Naming another instance removes only its token.
	if urlFlag != "" {
		host, err := NormalizeHost(urlFlag)
		if err != nil {
			return "", err
		}
		if host != f.Host {
			return "", kit.DeleteSecret(appName, host)
		}
	}
	// Also in file mode: an earlier login may have left a token in the keychain.
	if f.Host != "" {
		if err := kit.DeleteSecret(appName, f.Host); err != nil {
			if f.Token == "" {
				return "", fmt.Errorf("delete from keychain: %w", err)
			}
			warning = fmt.Sprintf("could not check the keychain for an older token: %v", err)
		}
	}
	return warning, kit.RemoveConfig(appName)
}
