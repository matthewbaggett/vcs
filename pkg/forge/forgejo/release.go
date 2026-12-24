package forgejo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.ReleaseManager    = (*Client)(nil)
	_ forge.ReleaseDownloader = (*Client)(nil)
)

// ReleaseAssetGet writes the content of one file to w. The address is the download link that the
// server names. The token goes to that link only when it is on the origin of the server.
func (c *Client) ReleaseAssetGet(ctx context.Context, a forge.ReleaseAsset, w io.Writer) (int64, error) {
	return forge.Download(ctx, c.cfg.HTTP, c.cfg.BaseURL, a.URL, c.authorize, w)
}

// uploadTimeout is the longest time for one file upload. The default of the client is too short
// for a large file.
const uploadTimeout = 30 * time.Minute

type releaseJSON struct {
	ID         int64       `json:"id"`
	Tag        string      `json:"tag_name"`
	Title      string      `json:"name"`
	Body       string      `json:"body"`
	Target     string      `json:"target_commitish"`
	Draft      bool        `json:"draft"`
	Prerelease bool        `json:"prerelease"`
	Created    string      `json:"created_at"`
	Published  string      `json:"published_at"`
	URL        string      `json:"html_url"`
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

func (r releaseJSON) out() forge.Release {
	out := forge.Release{ID: r.ID, Tag: r.Tag, Title: r.Title, Body: r.Body, Target: r.Target, Draft: r.Draft,
		Prerelease: r.Prerelease, Created: r.Created, Published: r.Published, URL: r.URL}
	for _, a := range r.Assets {
		out.Assets = append(out.Assets, a.out())
	}
	return out
}

// ReleaseList reads the releases of the repository, newest first.
func (c *Client) ReleaseList(ctx context.Context, limit int) ([]forge.Release, error) {
	var out []forge.Release
	for page := 1; page <= 100; page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/releases?limit=50&page=%d", c.cfg.Repo, page))
		if err != nil {
			return nil, err
		}
		var rows []releaseJSON
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("the server did not return a list of releases")
		}
		for _, r := range rows {
			out = append(out, r.out())
		}
		// A server can cap a page below 50, so only an empty page ends the list.
		if len(rows) == 0 || (limit > 0 && len(out) >= limit) {
			break
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// writeRelease sends one release as JSON and reads the release that the server answers with.
func (c *Client) writeRelease(ctx context.Context, method, path string, payload any) (forge.Release, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return forge.Release{}, err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+"/api/v1/"+path, bytes.NewReader(raw))
	if err != nil {
		return forge.Release{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	c.authorize(req)
	body, err := c.send(req, path)
	if err != nil {
		return forge.Release{}, err
	}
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
	return c.writeRelease(ctx, http.MethodPost, fmt.Sprintf("repos/%s/releases", c.cfg.Repo), payload)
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
	return c.writeRelease(ctx, http.MethodPatch, fmt.Sprintf("repos/%s/releases/%d", c.cfg.Repo, id), payload)
}

// ReleaseDelete removes one release and its files. The tag stays.
func (c *Client) ReleaseDelete(ctx context.Context, id int64) error {
	return c.sendJSON(ctx, http.MethodDelete, fmt.Sprintf("repos/%s/releases/%d", c.cfg.Repo, id), nil)
}

// ReleaseTagDelete removes a tag. A tag that is not there is no error.
func (c *Client) ReleaseTagDelete(ctx context.Context, tag string) error {
	err := c.sendJSON(ctx, http.MethodDelete, fmt.Sprintf("repos/%s/tags/%s", c.cfg.Repo, url.PathEscape(tag)), nil)
	if errors.Is(err, forge.ErrNotFound) {
		return nil
	}
	return err
}

// ReleaseAssetUpload sends one file as a multipart form. It streams the file and tries once.
func (c *Client) ReleaseAssetUpload(ctx context.Context, rel forge.Release, name string, r io.Reader, size int64) (forge.ReleaseAsset, error) {
	var head bytes.Buffer
	mw := multipart.NewWriter(&head)
	if _, err := mw.CreateFormFile("attachment", name); err != nil {
		return forge.ReleaseAsset{}, err
	}
	tail := "\r\n--" + mw.Boundary() + "--\r\n"
	length := int64(head.Len()) + size + int64(len(tail))
	path := fmt.Sprintf("repos/%s/releases/%d/assets?name=%s", c.cfg.Repo, rel.ID, url.QueryEscape(name))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/api/v1/"+path,
		io.MultiReader(&head, r, bytes.NewBufferString(tail)))
	if err != nil {
		return forge.ReleaseAsset{}, err
	}
	req.ContentLength = length
	req.Header.Set("Content-Type", mw.FormDataContentType())
	c.authorize(req)
	hc := *c.cfg.HTTP
	hc.Timeout = uploadTimeout
	up := &Client{cfg: c.cfg}
	up.cfg.HTTP = &hc
	body, err := up.send(req, path)
	if err != nil {
		return forge.ReleaseAsset{}, err
	}
	var a assetJSON
	if json.Unmarshal(body, &a) != nil || a.ID == 0 {
		return forge.ReleaseAsset{}, fmt.Errorf("the server did not return the file")
	}
	return a.out(), nil
}

// ReleaseAssetDelete removes one file of a release.
func (c *Client) ReleaseAssetDelete(ctx context.Context, releaseID, assetID int64) error {
	return c.sendJSON(ctx, http.MethodDelete, fmt.Sprintf("repos/%s/releases/%d/assets/%d", c.cfg.Repo, releaseID, assetID), nil)
}
