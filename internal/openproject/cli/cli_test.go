package cli

import (
	"bytes"
	"errors"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

// fakeServer records write requests, leaving out validation-only form calls.
func fakeServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var writes []string
	routes := map[string]string{
		"GET /api/v3/work_packages/7": `{"id":7,"lockVersion":3,"subject":"Demo","startDate":null,"dueDate":null,
			"_links":{"status":{"href":"/api/v3/statuses/1","title":"New"},"type":{"href":"/api/v3/types/1","title":"Task"}}}`,
		"GET /api/v3/statuses":              `{"total":2,"_embedded":{"elements":[{"id":1,"name":"New"},{"id":7,"name":"In progress"}]}}`,
		"POST /api/v3/work_packages/7/form": `{"_embedded":{"validationErrors":{}}}`,
		"PATCH /api/v3/work_packages/7": `{"id":7,"subject":"Demo","startDate":"2026-03-05",
			"_links":{"status":{"title":"In progress"},"type":{"title":"Task"}}}`,
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, _ := r.BasicAuth(); user != "apikey" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		key := r.Method + " " + r.URL.Path
		if r.Method != http.MethodGet && !strings.HasSuffix(r.URL.Path, "/form") {
			body, _ := io.ReadAll(r.Body)
			writes = append(writes, key+" "+string(body))
		}
		res, ok := routes[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(w, res)
	}))
	t.Cleanup(s.Close)
	return s, &writes
}

func run(t *testing.T, url, stdin string, interactive bool, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	a := &app{
		in: strings.NewReader(stdin), out: &out, err: &out,
		interactive: func() bool { return interactive },
		now:         func() time.Time { return time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC) },
		client:      func() (*api.Client, error) { return api.New(url, "secret"), nil },
	}
	cmd := a.root()
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestUpdateNeedsConfirmation(t *testing.T) {
	for name, tc := range map[string]struct {
		stdin       string
		interactive bool
	}{
		"no terminal":  {"y\n", false},
		"answered no":  {"n\n", true},
		"empty answer": {"\n", true},
		"closed stdin": {"", true},
	} {
		t.Run(name, func(t *testing.T) {
			s, writes := fakeServer(t)
			_, err := run(t, s.URL, tc.stdin, tc.interactive, "wp", "update", "7", "-s", "in progress")
			if !errors.Is(err, kit.ErrNotConfirmed) {
				t.Fatalf("err = %v, want ErrNotConfirmed", err)
			}
			if len(*writes) != 0 {
				t.Fatalf("wrote without confirmation: %v", *writes)
			}
		})
	}
}

func TestUpdateFillsStartDate(t *testing.T) {
	for name, tc := range map[string]struct {
		stdin       string
		interactive bool
		extra       []string
	}{
		"prompt": {"y\n", true, nil},
		"--yes":  {"", false, []string{"--yes"}},
	} {
		t.Run(name, func(t *testing.T) {
			s, writes := fakeServer(t)
			args := append([]string{"wp", "update", "7", "-s", "In progress"}, tc.extra...)
			out, err := run(t, s.URL, tc.stdin, tc.interactive, args...)
			if err != nil {
				t.Fatal(err, out)
			}
			want := `PATCH /api/v3/work_packages/7 {"_links":{"status":{"href":"/api/v3/statuses/7"}},"lockVersion":3,"startDate":"2026-03-05"}`
			if len(*writes) != 1 || (*writes)[0] != want {
				t.Fatalf("writes = %v, want %s", *writes, want)
			}
			if !strings.Contains(out, "start date (auto): 2026-03-05") {
				t.Fatalf("preview does not show the automatic date:\n%s", out)
			}
		})
	}
}

func TestUpdateDateNone(t *testing.T) {
	s, writes := fakeServer(t)
	out, err := run(t, s.URL, "", false, "wp", "update", "7", "-s", "In progress", "--start", "none", "--due", "none", "--yes")
	if err != nil {
		t.Fatal(err, out)
	}
	want := `PATCH /api/v3/work_packages/7 {"_links":{"status":{"href":"/api/v3/statuses/7"}},"dueDate":null,"lockVersion":3,"startDate":null}`
	if len(*writes) != 1 || (*writes)[0] != want {
		t.Fatalf("writes = %v, want %s", *writes, want)
	}
	if !strings.Contains(out, "start date: none") || strings.Contains(out, "(auto)") {
		t.Fatalf("unexpected preview:\n%s", out)
	}
}

func TestUpdateEstimate(t *testing.T) {
	for value, want := range map[string]struct{ body, preview string }{
		"40":    {`"PT40H0M"`, "estimate: 40.00h"},
		"1h30m": {`"PT1H30M"`, "estimate: 1.50h"},
		"none":  {`null`, "estimate: none"},
	} {
		t.Run(value, func(t *testing.T) {
			s, writes := fakeServer(t)
			out, err := run(t, s.URL, "", false, "wp", "update", "7", "--estimate", value, "--yes")
			if err != nil {
				t.Fatal(err, out)
			}
			body := `PATCH /api/v3/work_packages/7 {"estimatedTime":` + want.body + `,"lockVersion":3}`
			if len(*writes) != 1 || (*writes)[0] != body {
				t.Fatalf("writes = %v, want %s", *writes, body)
			}
			if !strings.Contains(out, want.preview) {
				t.Fatalf("preview does not show the estimate:\n%s", out)
			}
		})
	}
	for _, value := range []string{"0", "-1", "Inf", "PT8H", ""} {
		s, writes := fakeServer(t)
		if _, err := run(t, s.URL, "", false, "wp", "update", "7", "--estimate", value, "--yes"); err == nil || len(*writes) != 0 {
			t.Errorf("--estimate %q accepted: %v", value, *writes)
		}
	}
}

func TestRowEstimate(t *testing.T) {
	if got := row(api.WorkPackage{EstimatedTime: "P1DT16H"}).Estimate; got != 40 {
		t.Errorf("estimate = %v, want 40", got)
	}
}

func TestUpdateShowsAssignee(t *testing.T) {
	for assignee, want := range map[string]string{
		`{"href":null}`: "(unassigned)",
		`{"href":"/api/v3/users/5","title":"Me"}`:    "(assignee: Me)",
		`{"href":"/api/v3/users/6","title":"Other"}`: "(assignee: Other, NOT YOU)",
	} {
		t.Run(want, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /api/v3/users/me", func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{"id":5,"name":"Me"}`)
			})
			mux.HandleFunc("GET /api/v3/work_packages/7", func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{"id":7,"subject":"Demo","_links":{"assignee":`+assignee+`}}`)
			})
			mux.HandleFunc("POST /api/v3/work_packages/7/form", func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{}`)
			})
			s := httptest.NewServer(mux)
			defer s.Close()
			out, err := run(t, s.URL, "", false, "wp", "update", "7", "--subject", "x")
			if !errors.Is(err, kit.ErrNotConfirmed) || !strings.Contains(out, "Update #7 Demo "+want+"\n") {
				t.Fatalf("err = %v\n%s", err, out)
			}
		})
	}
}

func TestAutoDate(t *testing.T) {
	var task api.WorkPackage
	task.Links.Type.Title = "Task"
	parent := task
	parent.Links.Children = []api.Link{{Href: "/api/v3/work_packages/2"}}
	dated := task
	dated.StartDate, dated.DueDate = "2026-01-01", "2026-01-02"

	for _, tc := range []struct {
		status string
		wp     api.WorkPackage
		want   string
	}{
		{"In progress", task, "startDate"},
		{"Closed", task, "dueDate"},
		{"Rejected", task, ""},
		{"On hold", task, ""},
		{"Closed", parent, ""},
		{"Closed", dated, ""},
		{"In progress", dated, ""},
	} {
		if got := autoDate(tc.status, tc.wp); got != tc.want {
			t.Errorf("autoDate(%q) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestInspect(t *testing.T) {
	o := checkOptions{now: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC), staleDays: 14, sinceDays: 90}
	w := api.WorkPackage{UpdatedAt: "2026-03-01T00:00:00Z", DueDate: "2026-03-10"}
	w.Links.Status.Title = "In progress"
	if got := inspect(w, false, o); len(got) != 3 {
		t.Errorf("open item: got %v", got)
	}
	w.DueDate, w.Links.Status.Title = "", "Closed"
	if got := inspect(w, true, o); len(got) != 1 {
		t.Errorf("closed item: got %v", got)
	}
	w.Links.Children = []api.Link{{Href: "x/2"}}
	if got := inspect(w, true, o); got != nil {
		t.Errorf("parent: got %v", got)
	}
}

func TestDurations(t *testing.T) {
	for in, want := range map[string]int{"1.5": 90, "1h30m": 90, "45m": 45, "24": 1440} {
		if got, err := parseHours(in, 24); err != nil || got != want {
			t.Errorf("parseHours(%q) = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"0", "-1", "25", "abc", "NaN", "Inf"} {
		if _, err := parseHours(in, 24); err == nil {
			t.Errorf("parseHours(%q) accepted", in)
		}
	}
	for in, want := range map[string]float64{"PT1H30M": 1.5, "PT45M": 0.75, "P1DT2H": 26, "PT0S": 0} {
		if got := isoHours(in); got != want {
			t.Errorf("isoHours(%q) = %v", in, got)
		}
	}
}

func TestMatch(t *testing.T) {
	items := []api.Status{{ID: 1, Name: "Tested"}, {ID: 2, Name: "In testing"}, {ID: 3, Name: "Test"}}
	key := func(s api.Status) (int, string) { return s.ID, s.Name }
	if s, err := kit.Match("status", "test", items, key); err != nil || s.ID != 3 {
		t.Errorf("exact name: %v %v", s, err)
	}
	if _, err := kit.Match("status", "est", items, key); err == nil {
		t.Error("ambiguous query accepted")
	}
}

func TestBuildTree(t *testing.T) {
	wp := func(id int, parent string) api.WorkPackage {
		w := api.WorkPackage{ID: id}
		w.Links.Parent.Href = parent
		return w
	}
	roots := buildTree([]api.WorkPackage{wp(3, "x/1"), wp(2, "x/1"), wp(1, "")}, map[int]bool{2: true, 3: true})
	if len(roots) != 1 || !roots[0].Context || len(roots[0].Children) != 2 || roots[0].Children[0].ID != 2 {
		t.Fatalf("unexpected tree: %+v", roots)
	}
}
