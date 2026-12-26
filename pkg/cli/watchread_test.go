package cli

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
	"git.grey.ooo/packages/vcs/pkg/watcher"
)

func TestPRReaderReadsWithTheTokenOfTheClient(t *testing.T) {
	var got []string
	env := Env{TokenClient: func(kind, base, repo, token string) (forge.Client, error) {
		got = []string{kind, base, repo, token}
		return nil, forge.ErrUnsupported
	}}
	w := watcher.Watch{Kind: "forgejo", Base: "https://git.example", Repo: "o/r", PR: 3, Token: "t"}
	if _, err := prReader(env)(context.Background(), w); !errors.Is(err, forge.ErrUnsupported) || len(got) != 4 || got[3] != "t" {
		t.Errorf("%v %v", got, err)
	}
	if _, err := prReader(Env{})(context.Background(), w); err == nil {
		t.Error("a build with no client factory read something")
	}
	// A client that cannot read events is no use to the watcher.
	env.TokenClient = func(string, string, string, string) (forge.Client, error) { return noFeedback{}, nil }
	if _, err := prReader(env)(context.Background(), w); !errors.Is(err, forge.ErrUnsupported) {
		t.Errorf("no events: %v", err)
	}
}

func TestPRReaderGivesASnapshot(t *testing.T) {
	h := &eventHost{state: "open", head: "aaaaaaaaaa", ci: "success", comments: comment("1", "maria", "please")}
	s := h.serve(t)
	env := Env{TokenClient: func(_, base, repo, token string) (forge.Client, error) {
		return forgejo.New(forgejo.Config{BaseURL: base, Repo: repo, Token: token}), nil
	}}
	raw, err := prReader(env)(context.Background(), watcher.Watch{Kind: "forgejo", Base: s.URL, Repo: "o/r", PR: 7, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	var snap prSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.PR != 7 || len(snap.Rows) != 1 || !snap.Trusted["maria"] || snap.Watch.HeadSHA != h.head {
		t.Errorf("snapshot: %s", raw)
	}
}
