package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"github.com/nekogravitycat/tracker-cli/internal/mantis/config"
)

type request struct {
	method, path, auth, body string
}

// run executes the CLI against a fake server and records what it received.
func run(t *testing.T, handler http.HandlerFunc, args ...string) (string, []request, error) {
	t.Helper()
	var seen []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(body)})
		handler(w, r)
	}))
	defer server.Close()
	t.Setenv(config.EnvURL, server.URL)
	t.Setenv(config.EnvToken, "test-token")

	a := &app{interactive: func() bool { return false }}
	cmd := a.rootCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), seen, err
}

func oneIssue(w http.ResponseWriter, _ *http.Request) {
	fmt.Fprint(w, `{"issues":[{"id":7,"summary":"Broken","status":{"name":"new"}}],"note":{"id":9}}`)
}

func TestWritesNeedYes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "log.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"note":   {"issue", "comment", "7", "-m", "hi"},
		"update": {"issue", "update", "7", "--status", "resolved"},
		"attach": {"attach", "add", "7", file},
		"create": {"issue", "create", "--project", "1", "--category", "General", "--summary", "s", "--description", "d"},
	} {
		t.Run(name, func(t *testing.T) {
			_, seen, err := run(t, oneIssue, args...)
			if !errors.Is(err, kit.ErrNotConfirmed) {
				t.Fatalf("err = %v, want ErrNotConfirmed", err)
			}
			for _, r := range seen {
				if r.method != http.MethodGet {
					t.Fatalf("sent %s %s without --yes", r.method, r.path)
				}
			}
		})
	}
}

func TestAddNote(t *testing.T) {
	_, seen, err := run(t, oneIssue, "issue", "comment", "7", "-m", "hi", "--private", "-y")
	if err != nil {
		t.Fatal(err)
	}
	last := seen[len(seen)-1]
	if last.method != http.MethodPost || last.path != "/api/rest/issues/7/notes" {
		t.Fatalf("got %s %s", last.method, last.path)
	}
	if last.auth != "test-token" {
		t.Fatalf("Authorization = %q, want the bare token", last.auth)
	}
	var body struct {
		Text      string `json:"text"`
		ViewState struct {
			Name string `json:"name"`
		} `json:"view_state"`
	}
	if err := json.Unmarshal([]byte(last.body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Text != "hi" || body.ViewState.Name != "private" {
		t.Fatalf("body = %s", last.body)
	}
}

func TestListFiltersAcrossPages(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		var issues []string
		count := map[int]int{1: pageSize, 2: 2}[page]
		for i := range count {
			status := "closed"
			if page == 2 {
				status = "new"
			}
			issues = append(issues, fmt.Sprintf(`{"id":%d,"status":{"name":%q}}`, page*1000+i, status))
		}
		fmt.Fprintf(w, `{"issues":[%s]}`, strings.Join(issues, ","))
	}
	out, seen, err := run(t, handler, "issue", "list", "-a", "any", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var issues []struct{ ID int }
	if err := json.Unmarshal([]byte(out), &issues); err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || len(seen) != 2 {
		t.Fatalf("got %d issues in %d requests", len(issues), len(seen))
	}
}

func TestDownloadStaysInDirectory(t *testing.T) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"files":[{"id":3,"filename":"../../evil:name.txt","content":"aGk="}]}`)
	}
	dir := t.TempDir()
	if _, _, err := run(t, handler, "attach", "get", "7", "--dir", dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "3-.._.._evil_name.txt"))
	if err != nil || string(data) != "hi" {
		t.Fatalf("data = %q, err = %v", data, err)
	}
	if _, _, err := run(t, handler, "attach", "get", "7", "--dir", dir); err == nil {
		t.Fatal("expected a refusal to overwrite")
	}
}

func TestRedirectDoesNotForwardToken(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked = true }))
	defer other.Close()
	handler := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}
	if _, _, err := run(t, handler, "whoami"); err == nil || leaked {
		t.Fatalf("err = %v, leaked = %v", err, leaked)
	}
}

func TestNormalizeURL(t *testing.T) {
	got, err := config.NormalizeURL("https://mantis.example.com/bugs/api/rest/")
	if err != nil || got != "https://mantis.example.com/bugs" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := config.NormalizeURL("http://mantis.example.com"); err == nil {
		t.Fatal("plain http must be refused for remote hosts")
	}
}

func TestListDefaultsToMyUnresolved(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/rest/users/me" {
			fmt.Fprint(w, `{"id":1,"name":"me.user"}`)
			return
		}
		if r.URL.Query().Get("filter_id") == "assigned" {
			fmt.Fprint(w, `{"issues":[{"id":1,"status":{"name":"new"}}]}`)
			return
		}
		fmt.Fprint(w, `{"issues":[{"id":2,"status":{"name":"closed"},"handler":{"name":"me.user"}},`+
			`{"id":3,"status":{"name":"closed"},"handler":{"name":"other"}}]}`)
	}
	for _, tc := range []struct {
		args []string
		want []int
	}{
		{nil, []int{1}},
		{[]string{"-s", "closed"}, []int{2}},
		{[]string{"-s", "closed", "-a", "any"}, []int{2, 3}},
	} {
		out, _, err := run(t, handler, append([]string{"issue", "list", "--json"}, tc.args...)...)
		if err != nil {
			t.Fatal(err)
		}
		var issues []struct{ ID int }
		if err := json.Unmarshal([]byte(out), &issues); err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, i := range issues {
			got = append(got, i.ID)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("list %v = %v, want %v", tc.args, got, tc.want)
		}
	}
}
