// Package mantis is a minimal client for the MantisBT REST API.
package mantis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client talks to one Mantis instance with one API token.
type Client struct {
	base  string
	token string
	http  *http.Client

	// ServerVersion is taken from the last response's X-Mantis-Version header.
	ServerVersion string
}

// NewClient returns a client for the Mantis installed at baseURL.
func NewClient(baseURL, token string) *Client {
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		token: token,
		http: &http.Client{
			Timeout: 2 * time.Minute,
			// A redirect would carry the token to wherever the server points,
			// and Mantis only redirects API calls when something is wrong.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// APIError is a non-2xx answer from Mantis.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("mantis returned HTTP %d: %s", e.Status, e.Message)
	if e.Status == http.StatusUnauthorized {
		msg += " (check the token; if it is correct, the web server may be dropping the Authorization header)"
	}
	return msg
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	target := c.base + "/api/rest/" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return err
	}
	// MantisBT before 2.29 expects the bare token and does not understand
	// "Bearer". 2.29 and later still accept the bare form as deprecated.
	req.Header.Set("Authorization", c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if v := res.Header.Get("X-Mantis-Version"); v != "" {
		c.ServerVersion = v
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var fault struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &fault) != nil || fault.Message == "" {
			fault.Message = http.StatusText(res.StatusCode)
		}
		return &APIError{Status: res.StatusCode, Message: fault.Message}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unexpected response from %s %s: %w", method, path, err)
	}
	return nil
}

// Me returns the account the token belongs to.
func (c *Client) Me(ctx context.Context) (*User, error) {
	var user User
	if err := c.do(ctx, http.MethodGet, "users/me", nil, nil, &user); err != nil {
		return nil, err
	}
	if user.Name == "" {
		return nil, errors.New("the server did not return a user; is the URL a Mantis installation?")
	}
	return &user, nil
}

// Projects lists the projects the user can access, with their categories.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var out struct {
		Projects []Project `json:"projects"`
	}
	err := c.do(ctx, http.MethodGet, "projects", nil, nil, &out)
	return out.Projects, err
}

// ListOptions selects one page of issues.
type ListOptions struct {
	ProjectID int
	// Filter is a built-in filter name (assigned, reported, monitored,
	// unassigned, any) or a saved filter ID.
	Filter   string
	Page     int
	PageSize int
	// Fields limits the returned fields. Empty means everything.
	Fields []string
}

// Issues returns one page of issues. A page past the end is empty.
func (c *Client) Issues(ctx context.Context, opt ListOptions) ([]Issue, error) {
	query := url.Values{}
	query.Set("page", strconv.Itoa(opt.Page))
	query.Set("page_size", strconv.Itoa(opt.PageSize))
	if opt.ProjectID != 0 {
		query.Set("project_id", strconv.Itoa(opt.ProjectID))
	}
	if opt.Filter != "" && opt.Filter != "any" {
		query.Set("filter_id", opt.Filter)
	}
	if len(opt.Fields) > 0 {
		query.Set("select", strings.Join(opt.Fields, ","))
	}
	var out struct {
		Issues []Issue `json:"issues"`
	}
	err := c.do(ctx, http.MethodGet, "issues", query, nil, &out)
	return out.Issues, err
}

// Issue returns one issue with its notes and attachment metadata.
func (c *Client) Issue(ctx context.Context, id int) (*Issue, error) {
	var out struct {
		Issues []Issue `json:"issues"`
	}
	if err := c.do(ctx, http.MethodGet, issuePath(id), nil, nil, &out); err != nil {
		return nil, err
	}
	if len(out.Issues) == 0 {
		return nil, fmt.Errorf("issue %d not found", id)
	}
	return &out.Issues[0], nil
}

// Files returns every file of an issue, including files attached to notes,
// with base64 content.
func (c *Client) Files(ctx context.Context, issueID int) ([]Attachment, error) {
	var out struct {
		Files []Attachment `json:"files"`
	}
	err := c.do(ctx, http.MethodGet, issuePath(issueID)+"/files", nil, nil, &out)
	return out.Files, err
}

// CreateIssue reports a new issue and returns it.
func (c *Client) CreateIssue(ctx context.Context, fields map[string]any) (*Issue, error) {
	var out struct {
		Issue Issue `json:"issue"`
	}
	if err := c.do(ctx, http.MethodPost, "issues", nil, fields, &out); err != nil {
		return nil, err
	}
	return &out.Issue, nil
}

// UpdateIssue changes only the given fields of an issue.
func (c *Client) UpdateIssue(ctx context.Context, id int, fields map[string]any) error {
	return c.do(ctx, http.MethodPatch, issuePath(id), nil, fields, nil)
}

// NewNote is a comment to add to an issue.
type NewNote struct {
	Text    string
	Private bool
	Files   []Upload
}

// AddNote adds a note and returns its ID.
func (c *Client) AddNote(ctx context.Context, issueID int, note NewNote) (int, error) {
	body := map[string]any{"text": note.Text}
	if note.Private {
		body["view_state"] = Ref{Name: "private"}
	}
	if len(note.Files) > 0 {
		body["files"] = note.Files
	}
	var out struct {
		Note Note `json:"note"`
	}
	if err := c.do(ctx, http.MethodPost, issuePath(issueID)+"/notes", nil, body, &out); err != nil {
		return 0, err
	}
	return out.Note.ID, nil
}

// AddFiles attaches files to an issue.
func (c *Client) AddFiles(ctx context.Context, issueID int, files []Upload) error {
	body := map[string]any{"files": files}
	return c.do(ctx, http.MethodPost, issuePath(issueID)+"/files", nil, body, nil)
}

func issuePath(id int) string {
	return "issues/" + strconv.Itoa(id)
}
