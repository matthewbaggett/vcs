package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// These tests hold the verbs to the scripts of agent-standards that they replace: vcs-board.sh,
// vcs-session.sh, vcs-attach.sh, and vcs-tick-merge.sh. Each case names the rule of the script.

// The --state flag is valid on `board list` only. The script exits 64 for the other verbs.
func TestBoardStateFlagIsForListOnly(t *testing.T) {
	for _, args := range [][]string{
		{"board", "view", "3", "--state", "open"},
		{"board", "add", "3", "5", "--state", "open"},
		{"board", "move", "3", "Done", "5", "--state", "closed"},
	} {
		if code, _, _ := run(t, fake{}, nil, true, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
	if code, _, _ := run(t, fake{}, nil, true, "board", "list", "--state", "open"); code == ExitUsage {
		t.Error("board list must accept --state")
	}
}

// --user is valid on `session login` only. The script exits 64 for the other verbs.
func TestSessionUserFlagIsForLoginOnly(t *testing.T) {
	for _, verb := range []string{"status", "import", "logout"} {
		if code, _, _ := run(t, fake{}, nil, false, "session", verb, "--user", "maria"); code != ExitUsage {
			t.Errorf("session %s --user: exit %d, want %d", verb, code, ExitUsage)
		}
	}
}

// The script read FORGEJO_USER and FORGEJO_PASSWORD. vcs reads them after its own names.
func TestFirstEnvPrefersTheNamesOfVcs(t *testing.T) {
	env := Env{Getenv: func(k string) string {
		return map[string]string{"VCS_USER": "a", "FORGEJO_USER": "b", "FORGEJO_PASSWORD": "pw"}[k]
	}}
	if got := firstEnv(env, "VCS_USER", "FORGEJO_USER"); got != "a" {
		t.Errorf("user %q, want a", got)
	}
	if got := firstEnv(env, "VCS_PASSWORD", "FORGEJO_PASSWORD"); got != "pw" {
		t.Errorf("password %q, want pw", got)
	}
	if got := firstEnv(env, "NONE"); got != "" {
		t.Errorf("got %q for an unset name", got)
	}
}

// commentFails uploads without a problem, and then fails the comment.
type commentFails struct{ fake }

func (commentFails) Comment(context.Context, int, string) (int64, string, error) {
	return 0, "", errors.New("the server said no")
}

func attachFile(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// A failed comment says "the comment failed" and exits 1. The upload rows stay on stdout.
func TestAttachCommentFailure(t *testing.T) {
	c := commentFails{fake{assets: []forge.Asset{{Name: "a.png", URL: "https://x/a"}}}}
	code, out, errOut := run(t, c, nil, true, "attach", "5", attachFile(t), "--comment", "--title", "Proof")
	if code != ExitFail || !strings.Contains(errOut, "the comment failed") || out != "a.png\thttps://x/a\n" {
		t.Errorf("exit %d, out %q, err %q", code, out, errOut)
	}
}

// A failed upload names the file and exits 1.
func TestAttachUploadFailure(t *testing.T) {
	code, _, errOut := run(t, fake{err: errors.New("boom")}, nil, true, "attach", "5", attachFile(t))
	if code != ExitFail || !strings.Contains(errOut, "the upload of a.png failed") {
		t.Errorf("exit %d, err %q", code, errOut)
	}
}

// A host with no token exits 69 and does not name a file that failed.
func TestAttachWithNoTokenIsUnavailable(t *testing.T) {
	c := fake{err: errors.Join(errors.New("no token"), forge.ErrUnsupported)}
	code, _, errOut := run(t, c, nil, true, "attach", "5", attachFile(t))
	if code != ExitUnavailable || strings.Contains(errOut, "the upload of") {
		t.Errorf("exit %d, err %q", code, errOut)
	}
}

// Each bad call exits 64 before any request: no argument, a bad index, no file, an unknown
// flag, and a path that is not a file.
func TestAttachUsageErrors(t *testing.T) {
	file := attachFile(t)
	for _, args := range [][]string{
		{"attach"},
		{"attach", "x", file},
		{"attach", "5"},
		{"attach", "5", file, "--bogus"},
		{"attach", "5", filepath.Join(t.TempDir(), "missing.png")},
		{"attach", "5", t.TempDir()},
	} {
		if code, _, _ := run(t, fake{}, nil, true, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

// Two files give two rows, one for each upload, in order.
func TestAttachTwoFilesGiveTwoRows(t *testing.T) {
	c := fake{assets: []forge.Asset{{Name: "a.png", URL: "https://x/a"}, {Name: "b.png", URL: "https://x/b"}}}
	f1, f2 := attachFile(t), attachFile(t)
	code, out, _ := run(t, c, nil, true, "attach", "5", f1, f2)
	if code != ExitOK || out != "a.png\thttps://x/a\nb.png\thttps://x/b\n" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

// readOnlyHost reads pull requests but can't merge. It embeds the two interfaces, so it shows
// their methods only, and it has no PRMerge.
type readOnlyHost struct {
	forge.Client
	forge.Reader
}

// A host that can't merge exits 69 before any row prints. The script printed no row first.
func TestPRTickOnAHostThatCannotMergeExits69BeforeAnyRow(t *testing.T) {
	h := readOnlyHost{
		Client: fake{pr: forge.PRStatus{State: "open", Mergeable: true, CI: "success", HeadSHA: "abc1234"}},
		Reader: reader{prs: []forge.PRInfo{{Number: 2, Base: "main"}, {Number: 3, Base: "main"}}},
	}
	code, out, errOut := run(t, h, nil, true, "pr", "tick", "--merge")
	if code != ExitUnavailable || out != "" || !strings.Contains(errOut, "no pr merge") {
		t.Errorf("exit %d, out %q, err %q", code, out, errOut)
	}
	// With no --merge it merges nothing, so it needs no merge call.
	if code, out, _ := run(t, h, nil, true, "pr", "tick"); code != ExitOK || !strings.HasPrefix(out, "WOULD-MERGE\t2\t") {
		t.Errorf("report: exit %d, out %q", code, out)
	}
}
