package kit

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCleanWriter(t *testing.T) {
	var out bytes.Buffer
	n, err := io.WriteString(CleanWriter(&out), "標題\x1b[2J\r\n\tok\u009b")
	if err != nil || n == 0 || out.String() != "標題[2J\n\tok" {
		t.Fatalf("got %q, %d, %v", out.String(), n, err)
	}
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"tracker.example.com":                    "https://tracker.example.com",
		"https://tracker.example.com/x/api/rest": "https://tracker.example.com/x",
		"http://localhost:8080/":                 "http://localhost:8080",
	} {
		if got, err := NormalizeURL(in, "/api/rest"); err != nil || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "http://tracker.example.com", "ftp://x", "https://u:p@x", "https://x?a=1"} {
		if _, err := NormalizeURL(in, "/api/rest"); err == nil {
			t.Errorf("NormalizeURL(%q) accepted", in)
		}
	}
}

func TestRedirects(t *testing.T) {
	var auth string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
	}))
	defer other.Close()
	var sameAuth string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/here":
			http.Redirect(w, r, "/there", http.StatusFound)
		default:
			sameAuth = r.Header.Get("Authorization")
		}
	}))
	defer origin.Close()

	get := func(c *http.Client, path string) int {
		req, err := http.NewRequest(http.MethodGet, origin.URL+path, strings.NewReader(""))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "secret")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if code := get(APIClient(), "/away"); code != http.StatusFound {
		t.Errorf("API client followed a redirect: %d", code)
	}
	auth = "unset"
	if code := get(DownloadClient(), "/away"); code != http.StatusOK || auth != "" {
		t.Errorf("download to another server: %d, Authorization = %q", code, auth)
	}
	if get(DownloadClient(), "/here"); sameAuth != "secret" {
		t.Errorf("download on the same server: Authorization = %q", sameAuth)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"../../a:b.txt": "3-.._.._a_b.txt",
		"CLAUDE.md":     "3-CLAUDE.md",
		"..":            "3-",
	} {
		if got := SafeName(3, in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}
