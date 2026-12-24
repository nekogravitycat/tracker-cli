package kit

import (
	"errors"
	"net/http"
	"time"
)

const timeout = 2 * time.Minute

// APIClient is for API calls. It never follows a redirect: that could carry the
// token to another server, or turn a write into a read that looks successful.
func APIClient() *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// DownloadClient is for fetching file content, which a server may keep in
// external storage. It follows redirects, but sends the token only to the
// scheme and host of the first request.
func DownloadClient() *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" && !isLoopback(req.URL) {
				return errors.New("refusing a redirect to a plain HTTP address")
			}
			if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}
}
