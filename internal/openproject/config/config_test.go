package config

import (
	"testing"

	"github.com/zalando/go-keyring"
)

func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	// os.UserConfigDir reads a different variable on each OS.
	for _, k := range []string{"AppData", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(k, dir)
	}
	t.Setenv(EnvHost, "")
	t.Setenv(EnvToken, "")
	keyring.MockInit()
}

func TestNormalizeHost(t *testing.T) {
	for in, want := range map[string]string{
		"op.example.com":          "https://op.example.com",
		"https://op.example.com/": "https://op.example.com",
		"http://localhost:8080":   "http://localhost:8080",
	} {
		if got, err := NormalizeHost(in); err != nil || got != want {
			t.Errorf("NormalizeHost(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "http://op.example.com", "ftp://x", "https://u:p@x"} {
		if _, err := NormalizeHost(in); err == nil {
			t.Errorf("NormalizeHost(%q) accepted", in)
		}
	}
}

func TestStorage(t *testing.T) {
	for name, insecure := range map[string]bool{"keychain": false, "file": true} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			if err := Save("https://a.example", "tok", insecure); err != nil {
				t.Fatal(err)
			}
			c, err := Load("")
			if err != nil || c.Token != "tok" || c.Host != "https://a.example" {
				t.Fatalf("Load = %+v, %v", c, err)
			}
			// Pointing at another host must not leak the stored token to it.
			t.Setenv(EnvHost, "https://b.example")
			if c, err := Load(""); err == nil {
				t.Fatalf("token reused for another host: %+v", c)
			}
			t.Setenv(EnvHost, "")
			if _, err := Delete(""); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(""); err == nil {
				t.Fatal("still logged in after Delete")
			}
		})
	}
}

func TestDeleteClearsEarlierKeychainToken(t *testing.T) {
	isolate(t)
	const host = "https://a.example"
	if err := Save(host, "old", false); err != nil {
		t.Fatal(err)
	}
	if err := Save(host, "new", true); err != nil {
		t.Fatal(err)
	}
	if _, err := Delete(""); err != nil {
		t.Fatal(err)
	}
	if token, err := keyring.Get(appName, host); err == nil {
		t.Fatalf("token left in the keychain: %q", token)
	}
}
