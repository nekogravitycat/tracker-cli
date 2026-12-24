package cli

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nekogravitycat/tracker-cli/internal/kit"
)

// relationServer has work packages 7, 8 and 9, where 9 blocks 7.
func relationServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var writes []string
	mux := http.NewServeMux()
	reply := func(pattern, body string) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) })
	}
	reply("GET /api/v3/work_packages/7", `{"id":7,"subject":"Demo"}`)
	reply("GET /api/v3/work_packages/8", `{"id":8,"subject":"Mirror"}`)
	reply("GET /api/v3/work_packages/9", `{"id":9,"subject":"Blocker"}`)
	reply("GET /api/v3/work_packages/7/activities", `{}`)
	reply("GET /api/v3/work_packages/7/attachments", `{}`)
	mux.HandleFunc("GET /api/v3/relations", func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.FormValue("filters"), `[{"involved":{"operator":"=","values":["7"]}}]`; got != want {
			t.Errorf("filters = %s, want %s", got, want)
		}
		io.WriteString(w, `{"total":1,"_embedded":{"elements":[{"type":"blocks","reverseType":"blocked","_links":{
			"from":{"href":"/api/v3/work_packages/9","title":"Blocker"},"to":{"href":"/api/v3/work_packages/7","title":"Demo"}}}]}}`)
	})
	mux.HandleFunc("POST /api/v3/work_packages/7/relations", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		writes = append(writes, string(body))
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{}`)
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s, &writes
}

func TestRelate(t *testing.T) {
	s, writes := relationServer(t)

	out, err := run(t, s.URL, "", false, "wp", "relate", "7", "8")
	if !errors.Is(err, kit.ErrNotConfirmed) || len(*writes) != 0 {
		t.Fatalf("err = %v, writes = %v", err, *writes)
	}
	if !strings.Contains(out, "relates: #8 Mirror") {
		t.Fatalf("preview does not show the relation:\n%s", out)
	}

	if out, err := run(t, s.URL, "", false, "wp", "relate", "7", "#8", "-t", "follows", "--yes"); err != nil {
		t.Fatal(err, out)
	}
	want := `{"_links":{"to":{"href":"/api/v3/work_packages/8"}},"type":"follows"}`
	if len(*writes) != 1 || (*writes)[0] != want {
		t.Fatalf("writes = %v, want %s", *writes, want)
	}
}

func TestRelateRefusesBeforePreview(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"already related": {[]string{"7", "9"}, "already related: #7 blocked #9"},
		"unknown type":    {[]string{"7", "8", "-t", "parent"}, `unknown relation type "parent"`},
	} {
		t.Run(name, func(t *testing.T) {
			s, writes := relationServer(t)
			_, err := run(t, s.URL, "", false, append([]string{"wp", "relate", "--yes"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || len(*writes) != 0 {
				t.Fatalf("err = %v, writes = %v", err, *writes)
			}
		})
	}
}

func TestShowRelations(t *testing.T) {
	s, _ := relationServer(t)
	if out, err := run(t, s.URL, "", false, "wp", "show", "7"); err != nil || !strings.Contains(out, "Relation: blocked #9 Blocker") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if out, err := run(t, s.URL, "", false, "wp", "show", "7", "--json"); err != nil || !strings.Contains(out, `"type": "blocked"`) {
		t.Fatalf("err = %v\n%s", err, out)
	}
}
