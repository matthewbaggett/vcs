package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/debuglog"
	"git.grey.ooo/packages/vcs/pkg/vault"
)

func TestDebugVerbs(t *testing.T) {
	dir := t.TempDir()
	v := &vault.Vault{Dir: dir, KeyDir: filepath.Join(dir, "keys")}
	var out, errs bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &errs, ConfigDir: dir, Vault: v,
		Getenv: func(name string) string {
			return map[string]string{"VCS_SESSION": "s1", "MY_VALUE": "from-env-value-1234"}[name]
		},
		RemoteURL: func() (string, error) { return "https://git.grey.ooo/o/r.git", nil },
		Exec: func(_ context.Context, _ string, _ []string, stdout, _ io.Writer) int {
			_, _ = io.WriteString(stdout, "main\n")
			return 0
		},
		Debug: &debuglog.Log{Dir: dir, Vault: v},
	}
	run := func(want int, args ...string) string {
		t.Helper()
		out.Reset()
		errs.Reset()
		if code := Run(context.Background(), args, env); code != want {
			t.Fatalf("%v: exit %d, %s", args, code, errs.String())
		}
		return out.String()
	}
	// With no vault and no log, there is nothing to read.
	if got := run(ExitOK, "debug", "export"); got != "" {
		t.Fatal(got)
	}
	if err := v.Put(vault.TokenEntry("x"), "stored-token-value", true); err != nil {
		t.Fatal(err)
	}
	run(ExitOK, "version")
	run(ExitUsage, "nothing", "here", "--from-env", "MY_VALUE", "from-env-value-1234")
	run(ExitOK, "version", "--debug=false")
	got := run(ExitOK, "debug", "export")
	if strings.Count(got, "\n") != 2 || strings.Contains(got, "from-env-value") || !strings.Contains(got, `"branch":"main"`) || !strings.Contains(got, `"exit":64`) {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"--kind", "request"}, {"--session", "s2"}, {"--until", "2000-01-01"}, {"--since", "2999-01-01T00:00:00Z"}} {
		if got := run(ExitOK, append([]string{"debug", "export"}, args...)...); got != "" {
			t.Fatal(args, got)
		}
	}
	if got := run(ExitOK, "debug", "export", "--since", "1h", "--session", "s1", "--kind", "command"); strings.Count(got, "\n") != 2 {
		t.Fatal(got)
	}
	got = run(ExitOK, "debug", "stats")
	if !strings.Contains(got, "command\t2\n") || !strings.Contains(got, "frames\t2\n") || !strings.Contains(got, "oldest\t") {
		t.Fatal(got)
	}
	if got := run(ExitOK, "debug", "purge", "--before", "2000-01-01"); got != "removed 0\n" {
		t.Fatal(got)
	}
	if got := run(ExitOK, "debug", "purge", "--before", "0s"); got != "removed 2\n" {
		t.Fatal(got)
	}
	run(ExitUsage, "debug", "export", "--kind", "other")
	run(ExitUsage, "debug", "export", "--since", "soon")
	run(ExitUsage, "debug", "stats", "more")
	run(ExitUsage, "version", "--debug=maybe")

	// With the vault removed, the log has no key. A purge of the whole file still works.
	run(ExitOK, "version")
	if err := v.Delete(vault.TokenEntry("x")); err != nil {
		t.Fatal(err)
	}
	run(ExitFail, "debug", "export")
	run(ExitFail, "debug", "stats")
	run(ExitFail, "debug", "purge", "--before", "1h")
	run(ExitOK, "debug", "purge")
	if _, err := os.Stat(filepath.Join(dir, debuglog.FileName)); err == nil {
		t.Fatal("the log is still there")
	}
	// A log of an older key says so.
	if err := v.Put(vault.TokenEntry("x"), "stored-token-value", true); err != nil {
		t.Fatal(err)
	}
	run(ExitOK, "version")
	if err := v.Delete(vault.TokenEntry("x")); err != nil {
		t.Fatal(err)
	}
	if err := v.Put(vault.TokenEntry("x"), "stored-token-value", true); err != nil {
		t.Fatal(err)
	}
	run(ExitFail, "debug", "export")
	if !strings.Contains(errs.String(), "vcs debug purge") {
		t.Fatal(errs.String())
	}
}

func TestDebugFlag(t *testing.T) {
	for in, want := range map[string]string{
		"--debug pr status 1":          "pr status 1|true",
		"pr status 1 --debug=false":    "pr status 1|false",
		"comment add 1 --body --debug": "comment add 1 --body --debug|none",
		"git log --debug":              "git log --debug|none",
		"--debug git log --debug":      "git log --debug|true",
		"guard -- --debug":             "guard -- --debug|none",
	} {
		out, on, err := debugFlag(strings.Fields(in))
		got := strings.Join(out, " ") + "|none"
		if on != nil {
			got = strings.Join(out, " ") + "|false"
			if *on {
				got = strings.Join(out, " ") + "|true"
			}
		}
		if err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
}
