package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/nacl/box"
)

// adminHost is a fake GitHub for the admin routes. With refuse, each call answers that status.
func adminHost(t *testing.T, refuse int, public *[32]byte, writes *[]string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if refuse != 0 {
			w.WriteHeader(refuse)
			_, _ = w.Write([]byte(`{"message":"Must have admin rights to Repository."}`))
			return
		}
		body, _ := io.ReadAll(req.Body)
		switch {
		case req.URL.Path == "/graphql":
			if strings.Contains(string(body), `"after":"c1"`) {
				_, _ = w.Write([]byte(`{"data":{"repository":{"branchProtectionRules":{"pageInfo":{},"nodes":[{"pattern":"rel/*","restrictsPushes":true},{"pattern":"old","lockBranch":true},{"pattern":"free"}]}}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"repository":{"branchProtectionRules":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[{"pattern":"main","requiresStatusChecks":true,"requiredStatusCheckContexts":["build"],"requiresApprovingReviews":true,"requiredApprovingReviewCount":2,"isAdminEnforced":true}]}}}}`))
		case req.Method != http.MethodGet:
			*writes = append(*writes, strings.TrimSpace(req.Method+" "+req.URL.EscapedPath()+" "+string(body)))
			w.WriteHeader(http.StatusNoContent)
		case req.URL.Path == "/repos/o/r/actions/secrets":
			_, _ = w.Write([]byte(`{"total_count":2,"secrets":[{"name":"ZED","created_at":"d2"},{"name":"API","created_at":"d1"}]}`))
		case req.URL.Path == "/repos/o/r/actions/secrets/public-key":
			_, _ = w.Write([]byte(`{"key_id":"k1","key":"` + base64.StdEncoding.EncodeToString(public[:]) + `"}`))
		case req.URL.Path == "/repos/o/r/actions/runners":
			_, _ = w.Write([]byte(`{"runners":[{"id":2,"name":"b","status":"offline","labels":[]},{"id":1,"name":"a","status":"online","labels":[{"name":"linux"},{"name":"x64"}]}]}`))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, GraphQLURL: srv.URL + "/graphql", Repo: "o/r", HTTP: srv.Client()})
}

func TestSecrets(t *testing.T) {
	public, private, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var writes []string
	c, ctx := adminHost(t, 0, public, &writes), context.Background()
	got, err := c.SecretList(ctx)
	if err != nil || len(got) != 2 || got[0].Name != "API" || got[0].Created != "d1" {
		t.Errorf("list: %v %v", got, err)
	}
	const value = "not-a-real-value"
	if err := c.SecretSet(ctx, "API", value); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 1 || strings.Contains(writes[0], value) {
		t.Fatalf("the value went out unsealed, or not at all: %d writes", len(writes))
	}
	path, body, _ := strings.Cut(strings.TrimPrefix(writes[0], "PUT "), " ")
	var in struct {
		Value string `json:"encrypted_value"`
		Key   string `json:"key_id"`
	}
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	sealed, err := base64.StdEncoding.DecodeString(in.Value)
	if err != nil {
		t.Fatal(err)
	}
	opened, ok := box.OpenAnonymous(nil, sealed, public, private)
	if !ok || string(opened) != value || in.Key != "k1" || path != "/repos/o/r/actions/secrets/API" {
		t.Errorf("seal: ok=%v key=%s path=%s", ok, in.Key, path)
	}
	writes = nil
	if err := c.SecretDelete(ctx, "API"); err != nil || strings.Join(writes, "") != "DELETE /repos/o/r/actions/secrets/API" {
		t.Errorf("delete: %v %v", err, writes)
	}
}

func TestRunnersProtectionAndRename(t *testing.T) {
	var writes []string
	c, ctx := adminHost(t, 0, &[32]byte{}, &writes), context.Background()
	runners, err := c.RunnerList(ctx)
	if err != nil || len(runners) != 2 || runners[0].ID != 1 || strings.Join(runners[0].Labels, ",") != "linux,x64" {
		t.Errorf("runners: %v %v", runners, err)
	}
	rules, err := c.ProtectionList(ctx)
	if err != nil || len(rules) != 4 {
		t.Fatalf("rules: %v %v", rules, err)
	}
	if r := rules[0]; r.Rule != "main" || r.Approvals != 2 || r.Push != "none" || !r.Admins || strings.Join(r.Contexts, ",") != "build" {
		t.Errorf("main: %+v", r)
	}
	if rules[1].Push != "whitelist" || rules[2].Push != "none" || rules[3].Push != "all" {
		t.Errorf("push: %+v", rules)
	}
	if err := c.BranchRename(ctx, "feature/a#1", "feature/b"); err != nil || strings.Join(writes, "") != `POST /repos/o/r/branches/feature/a%231/rename {"new_name":"feature/b"}` {
		t.Errorf("rename: %v %v", err, writes)
	}
}

func TestAdminRefusal(t *testing.T) {
	ctx := context.Background()
	var writes []string
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		c := adminHost(t, status, &[32]byte{}, &writes)
		_, e1 := c.SecretList(ctx)
		_, e2 := c.RunnerList(ctx)
		for _, err := range []error{e1, e2, c.SecretSet(ctx, "A", "v"), c.SecretDelete(ctx, "A"), c.BranchRename(ctx, "a", "b")} {
			if err == nil || !strings.Contains(err.Error(), "admin rights on o/r") {
				t.Errorf("%d: %v", status, err)
			}
		}
	}
	if _, err := adminHost(t, http.StatusForbidden, &[32]byte{}, &writes).ProtectionList(ctx); err == nil || !strings.Contains(err.Error(), "admin rights") {
		t.Errorf("protection: %v", err)
	}
}
