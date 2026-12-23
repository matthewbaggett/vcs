package cli

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func runDetect(t *testing.T, miseCode int, args ...string) (code int, out, errs string) {
	t.Helper()
	// An empty PATH keeps the result the same on every machine.
	t.Setenv("PATH", t.TempDir())
	var o, e bytes.Buffer
	env := Env{
		Stdout: &o, Stderr: &e,
		Getenv: func(string) string { return "" },
		Exec:   func(context.Context, string, []string, io.Writer, io.Writer) int { return miseCode },
	}
	code = Run(context.Background(), append([]string{"hooks", "detect"}, args...), env)
	return code, o.String(), e.String()
}

func TestHooksDetectListsToolsAndTasks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "mise.toml"), "[tools]\nhk = \"2.13.0\"\n[tasks.hooks]\nrun = '''\nhk\n  install\n'''\n", 0o644)

	code, out, errs := runDetect(t, 0, root)
	if code != ExitOK || out != "tool\thk\t2.13.0\tmise\ntask\thooks\thk install\n" {
		t.Fatalf("code %d, out %q, errs %q", code, out, errs)
	}

	code, out, errs = runDetect(t, 1, root)
	if code != ExitUnavailable || !strings.Contains(out, "missing") || !strings.Contains(errs, "mise install") {
		t.Fatalf("missing tool: code %d, out %q, errs %q", code, out, errs)
	}

	code, out, _ = runDetect(t, 0, root, "--json")
	if code != ExitOK || !strings.Contains(out, `"found": "mise"`) || !strings.Contains(out, `"file": "mise.toml"`) {
		t.Fatalf("json: code %d, out %q", code, out)
	}
}

func TestHooksDetectFailures(t *testing.T) {
	root := t.TempDir()
	if code, out, errs := runDetect(t, 0, root); code != ExitOK || out != "" || !strings.Contains(errs, "no mise.toml") {
		t.Fatalf("no file: code %d, out %q, errs %q", code, out, errs)
	}
	writeFile(t, filepath.Join(root, "mise.toml"), "[tools", 0o644)
	if code, _, _ := runDetect(t, 0, root); code != ExitFail {
		t.Fatalf("bad file: code %d", code)
	}
	if code, _, _ := runDetect(t, 0, root, "extra"); code != ExitUsage {
		t.Fatalf("usage: code %d", code)
	}
}

func TestHooksRunExitCodes(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "hk.pkl"), "hooks {}\n", 0o644)
	bin := t.TempDir()
	env := Env{
		Getenv: func(string) string { return "" },
		Exec: func(_ context.Context, _ string, _ []string, stdout, _ io.Writer) int {
			fprintln(stdout, root)
			return 0
		},
	}
	for want, steps := range map[int]string{
		ExitOK:          `{"name":"a","status":"passed"},{"name":"b","status":"skipped"}`,
		ExitLint:        `{"name":"a","status":"failed","output":"bad line\\n"}`,
		ExitUnavailable: `{"name":"a","status":"failed","output":"sh: 1: nothing: not found"}`,
	} {
		writeFile(t, filepath.Join(bin, "hk"), "#!/bin/sh\ncat <<'EOF'\n{\"status\":\"passed\",\"steps\":["+steps+"]}\nEOF\n", 0o755)
		t.Setenv("PATH", bin+":/bin:/usr/bin")
		var out, errs bytes.Buffer
		env.Stdout, env.Stderr = &out, &errs
		code := Run(context.Background(), []string{"hooks", "run", "pre-commit", "--all", "--json"}, env)
		if code != want || !strings.Contains(errs.String(), "vcs: check pre-commit/a: ") || !strings.Contains(out.String(), `"hook": "pre-commit"`) {
			t.Fatalf("want %d: code %d, out %q, errs %q", want, code, out.String(), errs.String())
		}
	}
	for _, args := range [][]string{{"hooks", "run"}, {"hooks", "run", "commit-msg"}, {"hooks", "run", "pre-push", "file"}} {
		var out, errs bytes.Buffer
		env.Stdout, env.Stderr = &out, &errs
		if code := Run(context.Background(), args, env); code != ExitUsage {
			t.Fatalf("%v: code %d", args, code)
		}
	}
}
