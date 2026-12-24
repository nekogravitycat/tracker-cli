// Package api is a minimal client for the OpenProject API v3.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const (
	prefix   = "/api/v3"
	pageSize = 200
	// maxPages bounds a listing so a server that ignores paging cannot loop us.
	maxPages = 50
)

// Client talks to one OpenProject instance.
type Client struct {
	host  string
	token string
	http  *http.Client
	// files fetches attachment content, the one call that may be redirected.
	files *http.Client
}

// New returns a client for a normalized host.
func New(host, token string) *Client {
	return &Client{host: host, token: token, http: kit.APIClient(), files: kit.DownloadClient()}
}

// Error is a non-2xx response.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("openproject %d: %s", e.Status, e.Message) }

type errorBody struct {
	Message  string `json:"message"`
	Embedded struct {
		Errors []errorBody `json:"errors"`
	} `json:"_embedded"`
}

func (b errorBody) String() string {
	parts := []string{b.Message}
	for _, e := range b.Embedded.Errors {
		parts = append(parts, e.String())
	}
	return strings.Join(parts, " ")
}

func (c *Client) send(ctx context.Context, hc *http.Client, method, path, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.host+path, body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("apikey", c.token)
	req.Header.Set("Accept", "application/hal+json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		var eb errorBody
		if json.Unmarshal(raw, &eb) != nil || eb.Message == "" {
			eb.Message = http.StatusText(res.StatusCode)
		}
		if to := res.Header.Get("Location"); res.StatusCode < 400 && to != "" {
			eb.Message = "the server redirected to " + to + ", which is not followed; check the URL"
		}
		return nil, &Error{Status: res.StatusCode, Message: eb.String()}
	}
	return res, nil
}

func decode(res *http.Response, out any) error {
	defer res.Body.Close()
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// Do sends a JSON request. path is relative to /api/v3. A nil body sends none.
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	contentType := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r, contentType = bytes.NewReader(b), "application/json"
	} else if method != http.MethodGet {
		// OpenProject requires a JSON content type on every write request.
		contentType = "application/json"
	}
	res, err := c.send(ctx, c.http, method, prefix+path, contentType, r)
	if err != nil {
		return err
	}
	return decode(res, out)
}

// Get fetches path into out.
func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.Do(ctx, http.MethodGet, path, nil, out)
}

// Filter is one entry of the API's `filters` parameter.
type Filter struct {
	Name     string
	Operator string
	Values   []string
}

// Query builds the query string of a listing. sortBy may be empty.
func Query(filters []Filter, sortBy [][2]string) url.Values {
	q := url.Values{}
	list := make([]map[string]any, 0, len(filters))
	for _, f := range filters {
		values := f.Values
		if values == nil {
			values = []string{}
		}
		list = append(list, map[string]any{f.Name: map[string]any{"operator": f.Operator, "values": values}})
	}
	// Always sent: an absent parameter means "open only" for work packages.
	b, _ := json.Marshal(list)
	q.Set("filters", string(b))
	if len(sortBy) > 0 {
		s, _ := json.Marshal(sortBy)
		q.Set("sortBy", string(s))
	}
	return q
}

// List fetches every page of a collection.
func List[T any](ctx context.Context, c *Client, path string, q url.Values) ([]T, error) {
	if q == nil {
		q = url.Values{}
	}
	var all []T
	for page := 1; page <= maxPages; page++ {
		q.Set("pageSize", strconv.Itoa(pageSize))
		q.Set("offset", strconv.Itoa(page))
		var res struct {
			Total    int `json:"total"`
			Embedded struct {
				Elements []T `json:"elements"`
			} `json:"_embedded"`
		}
		if err := c.Get(ctx, path+"?"+q.Encode(), &res); err != nil {
			return nil, err
		}
		all = append(all, res.Embedded.Elements...)
		if len(res.Embedded.Elements) == 0 || len(all) >= res.Total {
			return all, nil
		}
	}
	return nil, fmt.Errorf("more than %d results, narrow the query", maxPages*pageSize)
}

// Form asks the server to validate a write without performing it. It returns
// the validation messages and the raw schema.
func (c *Client) Form(ctx context.Context, path string, body any) ([]string, json.RawMessage, error) {
	var res struct {
		Embedded struct {
			Schema           json.RawMessage `json:"schema"`
			ValidationErrors map[string]struct {
				Message string `json:"message"`
			} `json:"validationErrors"`
		} `json:"_embedded"`
	}
	if err := c.Do(ctx, http.MethodPost, path, body, &res); err != nil {
		return nil, nil, err
	}
	var msgs []string
	for field, v := range res.Embedded.ValidationErrors {
		msgs = append(msgs, field+": "+v.Message)
	}
	sort.Strings(msgs)
	return msgs, res.Embedded.Schema, nil
}

// Upload attaches a file to a work package.
func (c *Client) Upload(ctx context.Context, workPackage int, name string, content io.Reader) (Attachment, error) {
	var out Attachment
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	meta, err := json.Marshal(map[string]string{"fileName": name})
	if err != nil {
		return out, err
	}
	if err := w.WriteField("metadata", string(meta)); err != nil {
		return out, err
	}
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		return out, err
	}
	if _, err := io.Copy(part, content); err != nil {
		return out, err
	}
	if err := w.Close(); err != nil {
		return out, err
	}
	res, err := c.send(ctx, c.http, http.MethodPost, fmt.Sprintf("%s/work_packages/%d/attachments", prefix, workPackage), w.FormDataContentType(), &buf)
	if err != nil {
		return out, err
	}
	return out, decode(res, &out)
}

// Download streams an attachment's content into w.
func (c *Client) Download(ctx context.Context, id int, w io.Writer) error {
	res, err := c.send(ctx, c.files, http.MethodGet, fmt.Sprintf("%s/attachments/%d/content", prefix, id), "", nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, err = io.Copy(w, res.Body)
	return err
}
