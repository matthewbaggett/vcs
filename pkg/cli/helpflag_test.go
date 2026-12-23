package cli

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// runOffline runs a command line in an Env that fails the test on a call to the forge or to a
// program. It holds a stored push, so a look for red runs would call the forge.
func runOffline(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	client := func(string, string) (forge.Client, error) {
		t.Errorf("%v: called the forge", args)
		return nil, forge.ErrUnsupported
	}
	e := Env{
		Stdout: &out, Stderr: &errb, Stdin: noRead{},
		Getenv:    func(string) string { return "" },
		NewClient: client, QuietClient: client,
		WatchDir: t.TempDir(),
		Exec: func(_ context.Context, name string, a []string, _, _ io.Writer) int {
			t.Errorf("%v: ran %s %v", args, name, a)
			return 1
		},
	}
	rememberPush(e, pushed{Host: "h", Repo: "o/r", Ref: "b", SHA: "abc1234"})
	return Run(context.Background(), args, e), out.String(), errb.String()
}

func TestHelpFlagMatchesHelp(t *testing.T) {
	pages := map[string]string{
		"--help": "help", "-h": "help", "--caller agent -h": "help",
		"issue --help": "help issue", "issue -h": "help issue",
		"issue list --help": "help issue list", "issue list -h": "help issue list",
		"--repo o/r issue view 3 --help": "help issue view",
		"issue list --state=all --help":  "help issue list",
		"pr watch 3 --status --help":     "help pr watch",
		"ci artifact get 1 --help":       "help ci artifact get",
		"pr feedback list --pr 1 -h":     "help pr feedback list",
		"attach 3 shot.png --help":       "help attach",
		"doctor --help":                  "help doctor",
		"version --help":                 "help version",
		"help --help":                    "help help",
		"help pr --help":                 "help pr",
		"git --help":                     "help git",
		"git -h":                         "help git",
		"git -C dir --help":              "help git",
		"git commit --help":              "help git commit",
		"git -C dir push -h":             "help git push",
		"git commit -m text --help":      "help git commit",
		"git commit -mtext -h":           "help git commit",
		"git branch create --help":       "help git branch",
		"commit --help":                  "help git commit",
	}
	for line, page := range pages {
		code, out, errs := runOffline(t, strings.Fields(line)...)
		wantCode, want, _ := runOffline(t, strings.Fields(page)...)
		if wantCode != ExitOK || want == "" {
			t.Fatalf("%s: %d %q", page, wantCode, want)
		}
		if code != ExitOK || out != want || errs != "" {
			t.Errorf("vcs %s: %d %q %q, want the page of vcs %s", line, code, out, errs, page)
		}
	}
}

// Each verb of the tree answers --help, except the three that pass their flags on.
func TestHelpFlagOfEveryVerb(t *testing.T) {
	for _, v := range Tree {
		if v.Noun == "lexi" || v.Noun == "alex" || v.Noun == "vale" {
			continue
		}
		page := append([]string{v.Noun}, strings.Fields(v.Name)...)
		code, out, _ := runOffline(t, append(slices.Clone(page), "--help")...)
		_, want, _ := runOffline(t, append([]string{"help"}, page...)...)
		if code != ExitOK || out != want {
			t.Errorf("vcs %v --help: %d %q", page, code, out)
		}
	}
}

func TestHelpFlagUnknownPage(t *testing.T) {
	if code, _, errs := runOffline(t, "nope", "--help"); code != ExitUsage || !strings.Contains(errs, "no noun") {
		t.Errorf("noun: %d %q", code, errs)
	}
	if code, _, errs := runOffline(t, "git", "status", "--help"); code != ExitUsage || !strings.Contains(errs, "no verb") {
		t.Errorf("verb: %d %q", code, errs)
	}
}

// A -h that is the value of a flag, or a path, is not a call for help.
func TestHelpFlagAsValue(t *testing.T) {
	for _, line := range []string{
		"comment add 3 --body -h", "attach 3 f -o --help", "issue list",
		"git commit -m -h", "git commit -am --help", "git commit --message -h",
		"git commit -- -h", "git stash push -m -h", "git push -o -h",
		"git", "git -C dir", "lexi --help", "alex -h", "vale --help",
	} {
		if words, ok := helpRequest(strings.Fields(line)); ok {
			t.Errorf("%s: asked for help %v", line, words)
		}
	}
}
