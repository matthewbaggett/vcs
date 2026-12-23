package auth

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// TestRealForgejoTokens runs the probe on a throwaway Forgejo 15 or later. It needs:
//
//   - VCS_FORGEJO_API, the API root, such as http://127.0.0.1:3000/api/v1.
//   - VCS_FORGEJO_TOKENS, a directory with one token in each of the files full, repo, and
//     narrow. full holds each scope. repo holds write:repository and write:issue, limited to
//     tester/target. narrow holds read:repository.
//
// The server holds the private repositories tester/target, tester/other, and team/third, and
// the public repository tester/open.
func TestRealForgejoTokens(t *testing.T) {
	api, dir := os.Getenv("VCS_FORGEJO_API"), os.Getenv("VCS_FORGEJO_TOKENS")
	if api == "" || dir == "" {
		t.Skip("set VCS_FORGEJO_API and VCS_FORGEJO_TOKENS for a throwaway server")
	}
	probe := func(file, repo string) Report {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		r, err := Probe(context.Background(), nil, forge.KindForgejo, api, repo, Secret(strings.TrimSpace(string(data))))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s on %s: good=%v user=%q missing=%v wider=%q", file, repo, r.Good(), r.User, r.Missing, r.Wider)
		return r
	}

	full := probe("full", "tester/target")
	if !full.Good() || len(full.Missing) != 0 || full.Wider != "it reaches 2 more private repositories, 1 of them outside tester" {
		t.Errorf("full: %+v", full)
	}
	repo := probe("repo", "tester/target").ForRepo(forge.KindForgejo)
	if !repo.Good() || len(repo.Missing) != 0 || repo.Wider != "" {
		t.Errorf("a token for one repository: %+v", repo)
	}
	if other := probe("repo", "tester/other"); other.Good() {
		t.Errorf("the token read another repository: %+v", other)
	}
	narrow := probe("narrow", "tester/target")
	if !narrow.Good() || strings.Join(narrow.Missing, ",") != "read:user,read:issue,read:package" {
		t.Errorf("narrow: %+v", narrow)
	}
}
