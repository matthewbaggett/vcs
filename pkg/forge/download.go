package forge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// downloadTimeout is the longest time for one file download. The default of a driver is too
// short for a large file.
const downloadTimeout = 30 * time.Minute

// maxHops is the most redirects that one download follows.
const maxHops = 10

// Download gets one file from address and writes it to w. It follows the redirects itself.
// auth adds the credentials, and it runs only for a request to the origin of base: the same
// scheme, host, and port. After one request to another origin, no later request gets them.
// An https call never goes on to http. No error holds the query of an address, because a signed
// link keeps its secret there.
func Download(ctx context.Context, hc *http.Client, base, address string, auth func(*http.Request), w io.Writer) (int64, error) {
	home, err := url.Parse(base)
	if err != nil {
		return 0, fmt.Errorf("the address of the server is not valid")
	}
	ref, err := url.Parse(address)
	if err != nil || address == "" {
		return 0, fmt.Errorf("the server gave no address for the file")
	}
	next := home.ResolveReference(ref)
	noFollow := *hc
	noFollow.Timeout = downloadTimeout
	noFollow.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	trusted := true
	secure := home.Scheme == "https"
	for hop := 0; hop <= maxHops; hop++ {
		if next.Scheme != "https" && (next.Scheme != "http" || secure) {
			return 0, fmt.Errorf("the file address on %s does not use https", next.Host)
		}
		secure = next.Scheme == "https"
		trusted = trusted && next.Scheme == home.Scheme && strings.EqualFold(next.Host, home.Host)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next.String(), nil)
		if err != nil {
			return 0, fmt.Errorf("the server gave a file address that is not valid")
		}
		req.Header.Set("Accept", "application/octet-stream")
		if trusted {
			auth(req)
		}
		n, loc, err := downloadHop(&noFollow, req, trusted, w)
		if err != nil || loc == nil {
			return n, err
		}
		next = loc
	}
	return 0, fmt.Errorf("the download had more than %d redirects", maxHops)
}

// downloadHop makes one request. It copies a 2xx body to w, or it returns the address of a redirect.
func downloadHop(hc *http.Client, req *http.Request, trusted bool, w io.Writer) (int64, *url.URL, error) {
	host := req.URL.Host
	resp, err := hc.Do(req)
	if err != nil {
		// The message of this error holds the whole address. Keep only the cause, and drop a
		// cause that quotes the Location header.
		var ue *url.Error
		if errors.As(err, &ue) && !strings.Contains(ue.Err.Error(), "Location") {
			return 0, nil, fmt.Errorf("the request to %s failed: %w", host, ue.Err)
		}
		return 0, nil, fmt.Errorf("the request to %s failed", host)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		loc, err := resp.Location()
		if err != nil {
			return 0, nil, fmt.Errorf("%s sent a redirect with no address", host)
		}
		return 0, loc, nil
	case resp.StatusCode == http.StatusNotFound:
		if !trusted {
			return 0, nil, fmt.Errorf("%s does not have the file. It is not the server, so vcs sent no token: %w", host, ErrNotFound)
		}
		return 0, nil, fmt.Errorf("the file on %s: %w", host, ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		return 0, nil, fmt.Errorf("%s answered %d for the file", host, resp.StatusCode)
	}
	n, err := io.Copy(w, resp.Body)
	if err != nil {
		return n, nil, fmt.Errorf("the download from %s stopped: %w", host, err)
	}
	return n, nil, nil
}
