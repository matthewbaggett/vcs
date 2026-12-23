package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHooksCheckReportsAMissingOrStaleHook(t *testing.T) {
	r := newStagedRepo(t, false)
	r.write("hk.pkl", "hooks {}\n")
	bin := t.TempDir()
	// The fake hk declares pre-commit only.
	writeFile(t, filepath.Join(bin, "hk"), "#!/bin/sh\n[ \"$2\" = pre-commit ] && { echo '{\"steps\":[]}'; exit 0; }\necho \"Error: Hook '$2' not found\" >&2\nexit 1\n", 0o755)
	// The path leaves mise out, so that it cannot pick a real hk.
	t.Setenv("PATH", bin+":/usr/bin:/bin")

	check := func() (int, string) {
		var out bytes.Buffer
		env := Env{Stdout: &out, Stderr: &out, Getenv: os.Getenv, Exec: func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stdout, cmd.Stderr = stdout, stderr
			if cmd.Run() != nil {
				return 1
			}
			return 0
		}}
		return Run(context.Background(), []string{"hooks", "check", r.dir}, env), out.String()
	}
	want := func(name string, code int, text string) {
		t.Helper()
		if got, out := check(); got != code || !strings.Contains(out, text) {
			t.Errorf("%s: code %d, out %s", name, got, out)
		}
	}
	hook := func(stage, text string) {
		writeFile(t, filepath.Join(r.dir, ".git", "hooks", stage), "#!/bin/sh\n"+text+"\n", 0o755)
	}

	want("none", ExitFail, "pre-commit\tmissing")
	hook("pre-commit", "true")
	want("own hook", ExitFail, "pre-commit\tstale")
	hook("pre-commit", "exec hk run pre-commit")
	want("installed", ExitOK, "pre-commit\tok")
	hook("pre-push", "exec hk run pre-push")
	want("left over", ExitFail, "pre-push\tstale")
}
