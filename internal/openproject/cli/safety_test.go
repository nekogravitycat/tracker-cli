package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestAttachGetAndListLimit(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/work_packages/7/attachments":
			io.WriteString(w, `{"total":2,"_embedded":{"elements":[{"id":3,"fileName":"../CLAUDE.md"},{"id":4,"fileName":"b.txt"}]}}`)
		case "/api/v3/attachments/3/content":
			io.WriteString(w, "hi")
		case "/api/v3/work_packages":
			io.WriteString(w, `{"total":2,"_embedded":{"elements":[{"id":1},{"id":2}]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()

	dir := t.TempDir()
	args := []string{"attach", "get", "7", "--id", "3", "--dir", dir}
	if out, err := run(t, s.URL, "", false, args...); err != nil {
		t.Fatal(err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "3-.._CLAUDE.md"))
	if err != nil || string(data) != "hi" {
		t.Fatalf("data = %q, err = %v", data, err)
	}
	if _, err := run(t, s.URL, "", false, args...); err == nil {
		t.Fatal("expected a refusal to overwrite")
	}

	out, err := run(t, s.URL, "", false, "wp", "list", "--limit", "1", "--json")
	if err != nil || strings.Contains(out, `"id": 2`) || !strings.Contains(out, "showing the first 1") {
		t.Fatalf("err = %v\n%s", err, out)
	}
}
