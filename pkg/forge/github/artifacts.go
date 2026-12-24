package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type artifactJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size_in_bytes"`
	Expired bool   `json:"expired"`
}

// CIArtifacts lists the artifacts of one run, newest first, as the server sends them.
func (c *Client) CIArtifacts(ctx context.Context, runID int64) ([]forge.Artifact, error) {
	var out []forge.Artifact
	for page := 1; page <= 20; page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d/artifacts?per_page=100&page=%d", c.cfg.Repo, runID, page))
		if err != nil {
			return nil, err
		}
		var rows struct {
			Artifacts []artifactJSON `json:"artifacts"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("the server did not return an artifact list for run %d", runID)
		}
		for _, r := range rows.Artifacts {
			out = append(out, forge.Artifact{ID: r.ID, Name: r.Name, Size: r.Size, Expired: r.Expired})
		}
		if len(rows.Artifacts) < 100 {
			break
		}
	}
	return out, nil
}

// CIArtifactGet streams the zip archive of one artifact to w. GitHub answers 302 with a signed
// link. This side fetches that link without the token, so the token never reaches the storage
// host. 410 means the artifact expired.
func (c *Client) CIArtifactGet(ctx context.Context, a forge.Artifact, w io.Writer) (int64, error) {
	path := fmt.Sprintf("repos/%s/actions/artifacts/%d/zip", c.cfg.Repo, a.ID)
	noFollow := *c.cfg.HTTP
	noFollow.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	n, loc, err := c.stream(ctx, &noFollow, c.cfg.BaseURL+"/"+path, true, w)
	if err != nil || loc == "" {
		return n, err
	}
	// The signed link must never carry the token, and it must not hand the call on again.
	n, loc, err = c.stream(ctx, &noFollow, loc, false, w)
	if err == nil && loc != "" {
		err = fmt.Errorf("%s: the storage host sent a second redirect", path)
	}
	return n, err
}

// stream makes one GET and copies a 2xx body to w. It returns the Location of a redirect.
func (c *Client) stream(ctx context.Context, hc *http.Client, url string, auth bool, w io.Writer) (int64, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	if auth {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if c.cfg.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
		}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	path := strings.TrimPrefix(url, c.cfg.BaseURL+"/")
	if !auth {
		path = "the signed artifact link" // the query holds a signature. Keep it out of messages
	}
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Header.Get("Location") != "":
		return 0, resp.Header.Get("Location"), nil
	case resp.StatusCode == http.StatusNotFound:
		return 0, "", fmt.Errorf("%s: %w", path, forge.ErrNotFound)
	case resp.StatusCode == http.StatusGone:
		return 0, "", fmt.Errorf("%s: %w", path, errExpired)
	case resp.StatusCode >= 300:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return 0, "", &forge.Error{Status: resp.StatusCode, Path: path, Body: string(b)}
	}
	n, err := io.Copy(w, resp.Body)
	return n, "", err
}

var errExpired = errors.New("the artifact expired and the server removed it")
