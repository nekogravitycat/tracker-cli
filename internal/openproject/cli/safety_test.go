package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedirectedWriteFails(t *testing.T) {
	followed := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPatch:
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case r.URL.Path == "/elsewhere":
			followed = true
		case strings.HasSuffix(r.URL.Path, "/form"):
			io.WriteString(w, `{}`)
		default:
			io.WriteString(w, `{"id":7,"subject":"Demo"}`)
		}
	}))
	defer s.Close()
	out, err := run(t, s.URL, "", false, "wp", "update", "7", "--subject", "x", "--yes")
	if err == nil || followed || strings.Contains(out, "Updated") {
		t.Fatalf("err = %v, followed = %v\n%s", err, followed, out)
	}
}

func TestServerTextIsCleaned(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/work_packages/7" {
			io.WriteString(w, `{"id":7,"subject":"a\u001b[2Jb"}`)
			return
		}
		io.WriteString(w, `{}`)
	}))
	defer s.Close()
	for _, args := range [][]string{
		{"wp", "show", "7"},
		{"wp", "comment", "7", "-m", "hi"}, // the preview, which is not confirmed
	} {
		out, _ := run(t, s.URL, "", false, args...)
		if strings.ContainsRune(out, 0x1b) || !strings.Contains(out, "a[2Jb") {
			t.Errorf("%v: %q", args, out)
		}
	}
}
