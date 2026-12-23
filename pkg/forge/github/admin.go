package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"golang.org/x/crypto/nacl/box"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.SecretManager    = (*Client)(nil)
	_ forge.RunnerLister     = (*Client)(nil)
	_ forge.ProtectionLister = (*Client)(nil)
	_ forge.BranchRenamer    = (*Client)(nil)
)

// admin makes the refusal of a repository admin route clear. GitHub answers 403, and for some
// routes 404, to a token with no admin rights.
func (c *Client) admin(err error) error {
	var fe *forge.Error
	switch {
	case errors.As(err, &fe) && (fe.Status == http.StatusUnauthorized || fe.Status == http.StatusForbidden):
		return fmt.Errorf("the token needs admin rights on %s: %w", c.cfg.Repo, err)
	case errors.Is(err, forge.ErrNotFound):
		return fmt.Errorf("not found, or the token has no admin rights on %s: %w", c.cfg.Repo, err)
	}
	return err
}

// adminPages reads every page of an admin list route that wraps its rows in an object.
func (c *Client) adminPages(ctx context.Context, route, key string, add func(json.RawMessage) error) error {
	for page := 1; page <= maxPages; page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/%s?per_page=%d&page=%d", c.cfg.Repo, route, pageSize, page))
		if err != nil {
			return c.admin(err)
		}
		var obj map[string]json.RawMessage
		var rows []json.RawMessage
		if json.Unmarshal(body, &obj) != nil || json.Unmarshal(obj[key], &rows) != nil {
			return fmt.Errorf("the server did not return a list of %s", key)
		}
		for _, r := range rows {
			if err := add(r); err != nil {
				return fmt.Errorf("the server did not return a list of %s", key)
			}
		}
		if len(rows) < pageSize {
			return nil
		}
	}
	return fmt.Errorf("the list %s has more than %d pages", route, maxPages)
}

func (c *Client) secretURL(name string) string {
	return fmt.Sprintf("%s/repos/%s/actions/secrets/%s", c.cfg.BaseURL, c.cfg.Repo, url.PathEscape(name))
}

// SecretList reads the name and date of every Actions secret, sorted by name.
func (c *Client) SecretList(ctx context.Context) ([]forge.Secret, error) {
	var out []forge.Secret
	err := c.adminPages(ctx, "actions/secrets", "secrets", func(raw json.RawMessage) error {
		var r struct {
			Name    string `json:"name"`
			Created string `json:"created_at"`
		}
		err := json.Unmarshal(raw, &r)
		out = append(out, forge.Secret{Name: r.Name, Created: r.Created})
		return err
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

// SecretSet creates or replaces one secret. GitHub takes the value sealed with the public key
// of the repository only. No error text holds the value.
func (c *Client) SecretSet(ctx context.Context, name, value string) error {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/secrets/public-key", c.cfg.Repo))
	if err != nil {
		return c.admin(err)
	}
	var key struct {
		ID  string `json:"key_id"`
		Key string `json:"key"`
	}
	var public [32]byte
	err = json.Unmarshal(body, &key)
	raw, decodeErr := base64.StdEncoding.DecodeString(key.Key)
	if err != nil || decodeErr != nil || len(raw) != len(public) || key.ID == "" {
		return errors.New("the server did not return a public key for secrets")
	}
	copy(public[:], raw)
	sealed, err := box.SealAnonymous(nil, []byte(value), &public, rand.Reader)
	if err != nil {
		return err
	}
	_, err = c.send(ctx, http.MethodPut, c.secretURL(name), map[string]string{
		"encrypted_value": base64.StdEncoding.EncodeToString(sealed), "key_id": key.ID,
	})
	return c.admin(err)
}

// SecretDelete removes one secret.
func (c *Client) SecretDelete(ctx context.Context, name string) error {
	_, err := c.send(ctx, http.MethodDelete, c.secretURL(name), nil)
	return c.admin(err)
}

// RunnerList reads the self-hosted runners of the repository, sorted by id. GitHub gives no
// UUID and no version.
func (c *Client) RunnerList(ctx context.Context) ([]forge.Runner, error) {
	var out []forge.Runner
	err := c.adminPages(ctx, "actions/runners", "runners", func(raw json.RawMessage) error {
		var r struct {
			ID     int64   `json:"id"`
			Name   string  `json:"name"`
			Status string  `json:"status"`
			Labels []named `json:"labels"`
		}
		err := json.Unmarshal(raw, &r)
		run := forge.Runner{ID: r.ID, Name: r.Name, Status: r.Status}
		for _, l := range r.Labels {
			run.Labels = append(run.Labels, l.Name)
		}
		out = append(out, run)
		return err
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, err
}

const protectionQuery = `query($owner:String!,$name:String!,$after:String){repository(owner:$owner,name:$name){branchProtectionRules(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{pattern requiresStatusChecks requiredStatusCheckContexts requiresApprovingReviews requiredApprovingReviewCount restrictsPushes lockBranch isAdminEnforced}}}}`

// ProtectionList reads the branch protection rules. REST has no list of them, so this uses
// GraphQL. It does not read rulesets.
func (c *Client) ProtectionList(ctx context.Context) ([]forge.Protection, error) {
	var out []forge.Protection
	after := any(nil)
	for page := 1; page <= maxPages; page++ {
		var q struct {
			Repository struct {
				Rules struct {
					PageInfo struct {
						More bool   `json:"hasNextPage"`
						End  string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						Pattern         string   `json:"pattern"`
						Checks          bool     `json:"requiresStatusChecks"`
						Contexts        []string `json:"requiredStatusCheckContexts"`
						Reviews         bool     `json:"requiresApprovingReviews"`
						Approvals       int      `json:"requiredApprovingReviewCount"`
						RestrictsPushes bool     `json:"restrictsPushes"`
						Locked          bool     `json:"lockBranch"`
						Admins          bool     `json:"isAdminEnforced"`
					} `json:"nodes"`
				} `json:"branchProtectionRules"`
			} `json:"repository"`
		}
		if err := c.gql(ctx, protectionQuery, c.repoVars(map[string]any{"after": after}), &q); err != nil {
			if strings.Contains(err.Error(), "not accessible") {
				return nil, fmt.Errorf("the token needs admin rights on %s: %w", c.cfg.Repo, err)
			}
			return nil, c.admin(err)
		}
		rules := q.Repository.Rules
		for _, r := range rules.Nodes {
			p := forge.Protection{Rule: r.Pattern, Admins: r.Admins, Push: "all"}
			if r.Checks {
				p.Contexts = r.Contexts
			}
			if r.Reviews {
				p.Approvals = r.Approvals
			}
			// A rule that asks for a review also stops a direct push.
			switch {
			case r.Locked:
				p.Push = "none"
			case r.RestrictsPushes:
				p.Push = "whitelist"
			case r.Reviews:
				p.Push = "none"
			}
			out = append(out, p)
		}
		if !rules.PageInfo.More {
			return out, nil
		}
		after = rules.PageInfo.End
	}
	return nil, fmt.Errorf("the branch protection rules have more than %d pages", maxPages)
}

// BranchRename renames a branch on the server.
func (c *Client) BranchRename(ctx context.Context, old, name string) error {
	parts := strings.Split(old, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	_, err := c.post(ctx, fmt.Sprintf("repos/%s/branches/%s/rename", c.cfg.Repo, strings.Join(parts, "/")), map[string]string{"new_name": name})
	return c.admin(err)
}
