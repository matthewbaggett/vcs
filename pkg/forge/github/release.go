package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.ReleaseManager    = (*Client)(nil)
	_ forge.ReleaseDownloader = (*Client)(nil)
)

// ReleaseAssetGet writes the content of one file to w. GitHub answers with the file, or with 302
// to a signed link. The token never goes to the storage host.
func (c *Client) ReleaseAssetGet(ctx context.Context, a forge.ReleaseAsset, w io.Writer) (int64, error) {
	address := fmt.Sprintf("%s/repos/%s/releases/assets/%d", c.cfg.BaseURL, c.cfg.Repo, a.ID)
	return forge.Download(ctx, c.cfg.HTTP, c.cfg.BaseURL, address, func(req *http.Request) {
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if c.cfg.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
		}
	}, w)
}

// uploadTimeout is the longest time for one file upload. The default of the client is too short
// for a large file.
const uploadTimeout = 30 * time.Minute

type releaseJSON struct {
	ID         int64       `json:"id"`
	Tag        string      `json:"tag_name"`
	Title      *string     `json:"name"`
	Body       *string     `json:"body"`
	Target     string      `json:"target_commitish"`
	Draft      bool        `json:"draft"`
	Prerelease bool        `json:"prerelease"`
	Created    string      `json:"created_at"`
	Published  *string     `json:"published_at"`
	URL        string      `json:"html_url"`
	UploadURL  string      `json:"upload_url"`
	Assets     []assetJSON `json:"assets"`
}

type assetJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

func (a assetJSON) out() forge.ReleaseAsset {
	return forge.ReleaseAsset{ID: a.ID, Name: a.Name, Size: a.Size, URL: a.URL}
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (r releaseJSON) out() forge.Release {
	out := forge.Release{ID: r.ID, Tag: r.Tag, Title: text(r.Title), Body: text(r.Body), Target: r.Target, Draft: r.Draft,
		Prerelease: r.Prerelease, Created: r.Created, Published: text(r.Published), URL: r.URL, UploadURL: r.UploadURL}
	for _, a := range r.Assets {
		out.Assets = append(out.Assets, a.out())
	}
	return out
}

// ReleaseList reads the releases of the repository, newest first.
func (c *Client) ReleaseList(ctx context.Context, limit int) ([]forge.Release, error) {
	var out []forge.Release
	err := pages(ctx, c, fmt.Sprintf("repos/%s/releases", c.cfg.Repo), func(r releaseJSON) {
		out = append(out, r.out())
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, err
}

func parseRelease(body []byte) (forge.Release, error) {
	var r releaseJSON
	if json.Unmarshal(body, &r) != nil || r.ID == 0 {
		return forge.Release{}, fmt.Errorf("the server did not return the release")
	}
	return r.out(), nil
}

// ReleaseCreate makes one release.
func (c *Client) ReleaseCreate(ctx context.Context, in forge.NewRelease) (forge.Release, error) {
	payload := map[string]any{"tag_name": in.Tag, "name": in.Title, "body": in.Body, "draft": in.Draft, "prerelease": in.Prerelease}
	if in.Target != "" {
		payload["target_commitish"] = in.Target
	}
	body, err := c.post(ctx, fmt.Sprintf("repos/%s/releases", c.cfg.Repo), payload)
	if err != nil {
		return forge.Release{}, err
	}
	return parseRelease(body)
}

// ReleaseEdit changes the fields that are not nil.
func (c *Client) ReleaseEdit(ctx context.Context, id int64, in forge.ReleaseEdit) (forge.Release, error) {
	payload := map[string]any{}
	if in.Title != nil {
		payload["name"] = *in.Title
	}
	if in.Body != nil {
		payload["body"] = *in.Body
	}
	if in.Target != nil {
		payload["target_commitish"] = *in.Target
	}
	if in.Draft != nil {
		payload["draft"] = *in.Draft
	}
	if in.Prerelease != nil {
		payload["prerelease"] = *in.Prerelease
	}
	body, err := c.send(ctx, http.MethodPatch, fmt.Sprintf("%s/repos/%s/releases/%d", c.cfg.BaseURL, c.cfg.Repo, id), payload)
	if err != nil {
		return forge.Release{}, err
	}
	return parseRelease(body)
}

// ReleaseDelete removes one release and its files. The tag stays.
func (c *Client) ReleaseDelete(ctx context.Context, id int64) error {
	_, err := c.send(ctx, http.MethodDelete, fmt.Sprintf("%s/repos/%s/releases/%d", c.cfg.BaseURL, c.cfg.Repo, id), nil)
	return err
}

// ReleaseTagDelete removes a tag. A tag that is not there is no error.
func (c *Client) ReleaseTagDelete(ctx context.Context, tag string) error {
	parts := strings.Split(tag, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	_, err := c.send(ctx, http.MethodDelete, fmt.Sprintf("%s/repos/%s/git/refs/tags/%s", c.cfg.BaseURL, c.cfg.Repo, strings.Join(parts, "/")), nil)
	// GitHub answers 422 for a reference that does not exist.
	var fe *forge.Error
	if errors.Is(err, forge.ErrNotFound) || (errors.As(err, &fe) && fe.Status == http.StatusUnprocessableEntity) {
		return nil
	}
	return err
}

// uploadAddress turns the upload_url of a release into an address. The server names it, and the
// token goes with the file, so it must be on the host of the API, or on the upload host of GitHub.
func (c *Client) uploadAddress(raw, name string) (string, error) {
	raw, _, _ = strings.Cut(raw, "{")
	up, err := url.Parse(raw)
	if err != nil || raw == "" {
		return "", fmt.Errorf("the server gave no upload address")
	}
	base, err := url.Parse(c.cfg.BaseURL)
	if err != nil {
		return "", err
	}
	same := up.Scheme == base.Scheme && up.Host == base.Host
	public := c.cfg.BaseURL == DefaultBaseURL && up.Scheme == "https" && up.Host == "uploads.github.com"
	if !same && !public {
		return "", fmt.Errorf("the server gave an upload address on another host: %s", up.Host)
	}
	up.RawQuery = url.Values{"name": {name}}.Encode()
	return up.String(), nil
}

// ReleaseAssetUpload sends one file as the body. It tries once.
func (c *Client) ReleaseAssetUpload(ctx context.Context, rel forge.Release, name string, r io.Reader, size int64) (forge.ReleaseAsset, error) {
	addr, err := c.uploadAddress(rel.UploadURL, name)
	if err != nil {
		return forge.ReleaseAsset{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, r)
	if err != nil {
		return forge.ReleaseAsset{}, err
	}
	req.ContentLength = size
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Content-Type", "application/octet-stream")
	if c.cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	}
	hc := *c.cfg.HTTP
	hc.Timeout = uploadTimeout
	resp, err := hc.Do(req)
	if err != nil {
		return forge.ReleaseAsset{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := forge.ReadBody(resp.Body)
	if err != nil {
		return forge.ReleaseAsset{}, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return forge.ReleaseAsset{}, fmt.Errorf("%s: %w", addr, forge.ErrNotFound)
	case resp.StatusCode >= 300:
		return forge.ReleaseAsset{}, &forge.Error{Status: resp.StatusCode, Path: addr, Body: string(body)}
	}
	var a assetJSON
	if json.Unmarshal(body, &a) != nil || a.ID == 0 {
		return forge.ReleaseAsset{}, fmt.Errorf("the server did not return the file")
	}
	return a.out(), nil
}

// ReleaseAssetDelete removes one file. GitHub addresses a file by its id alone.
func (c *Client) ReleaseAssetDelete(ctx context.Context, _, assetID int64) error {
	_, err := c.send(ctx, http.MethodDelete, fmt.Sprintf("%s/repos/%s/releases/assets/%d", c.cfg.BaseURL, c.cfg.Repo, assetID), nil)
	return err
}
