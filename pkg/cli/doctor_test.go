package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goodProject writes a project that passes every doctor check. It uses the fixtures of the doctor
// package. The git hooks live in .git/hooks.
func goodProject(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "doctor", "testdata", "good")
	root := t.TempDir()
	for from, to := range map[string]string{
		"claude-settings.json": ".claude/settings.json",
		"mise.toml":            "mise.toml",
		"hk.pkl":               "hk.pkl",
	} {
		b, err := os.ReadFile(filepath.Join(src, from))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(root, to), string(b), 0o644)
	}
	writeFile(t, filepath.Join(root, ".claude", "hooks", "vcs-guard.sh"), "#!/bin/sh\n", 0o755)
	for _, h := range []string{"pre-commit", "pre-push"} {
		writeFile(t, filepath.Join(root, ".git", "hooks", h), "#!/bin/sh\n", 0o755)
	}
	return root
}

func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// runDoctor runs `vcs doctor` with a fake git that knows the hooks directory of root.
func runDoctor(t *testing.T, root, home string, args ...string) (code int, out, errs string) {
	t.Helper()
	var o, e bytes.Buffer
	env := Env{
		Stdout: &o, Stderr: &e, Version: "v0.0.10",
		Getenv: func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		},
		Exec: func(_ context.Context, name string, a []string, stdout, _ io.Writer) int {
			if name == "git" && len(a) > 2 && strings.Join(a[2:], " ") == "rev-parse --git-path hooks" {
				_, _ = io.WriteString(stdout, filepath.Join(root, ".git", "hooks")+"\n")
				return 0
			}
			return 1
		},
	}
	code = Run(context.Background(), args, env)
	return code, o.String(), e.String()
}

func TestDoctorVerb(t *testing.T) {
	root := goodProject(t)
	home := t.TempDir()

	code, out, errs := runDoctor(t, root, home, "doctor", root)
	if code != ExitOK || !strings.HasPrefix(out, "VCS DOCTOR: 15 ok, 0 to fix.\n") || errs != "" {
		t.Fatalf("good project: %d\n%s\n%s", code, out, errs)
	}

	// A bad project exits 1, and the FIX line names the step.
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), `{"permissions":{"allow":["Bash(git merge *)"]}}`, 0o644)
	code, out, _ = runDoctor(t, root, home, "doctor", root)
	if code != ExitFail || !strings.Contains(out, "[FIX] no-allow-conflict: remove from permissions.allow: Bash(git merge *) (~/.claude/settings.json)") {
		t.Fatalf("bad project: %d\n%s", code, out)
	}

	// --ci prints to stderr, reads no user settings, and keeps the exit code.
	code, out, errs = runDoctor(t, root, home, "doctor", root, "--ci")
	if code != ExitOK || out != "" || !strings.Contains(errs, "VCS DOCTOR: 14 ok, 0 to fix.") {
		t.Fatalf("--ci on a good project: %d\nout=%q\nerr=%q", code, out, errs)
	}
	if err := os.Remove(filepath.Join(root, "hk.pkl")); err != nil {
		t.Fatal(err)
	}
	code, out, errs = runDoctor(t, root, home, "doctor", root, "--ci")
	if code != ExitFail || out != "" || !strings.Contains(errs, "[FIX] hk-pre-push: no hk.pkl") {
		t.Fatalf("--ci on a bad project: %d\nout=%q\nerr=%q", code, out, errs)
	}

	// --json prints one object.
	code, out, _ = runDoctor(t, root, home, "doctor", root, "--json")
	var rep struct {
		OK     bool
		Checks []struct{ Name, Status, Message string }
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if code != ExitFail || rep.OK || len(rep.Checks) != 15 || rep.Checks[0].Name != "deny-gh" || rep.Checks[0].Status != "ok" {
		t.Errorf("json report: code=%d %+v", code, rep)
	}

	// Two directories are a usage error.
	if code, _, errs = runDoctor(t, root, home, "doctor", root, root); code != ExitUsage || !strings.Contains(errs, "usage: vcs doctor") {
		t.Errorf("two directories: %d %q", code, errs)
	}
}

// vcs git commit runs the settings checks of the doctor. A fix is a warning.
func TestCommitRunsDoctorSettingsChecks(t *testing.T) {
	r := newRig(t)
	t.Setenv("HOME", t.TempDir())
	d := r.newRepo("doc", "https://git.grey.ooo/Grey.ooo/widgets.git")
	r.git(d, "switch", "-c", "fix/doctor")
	// The test commits a shell file. It must not depend on an installed shellcheck.
	r.write(filepath.Join(d, ".vcs.toml"), "[checks]\nshellcheck = \"off\"\n", 0o644)

	// A project with no settings file has not adopted the rules. The check skips it.
	r.appendTo(filepath.Join(d, "file.txt"), "two\n")
	r.git(d, "add", "-A")
	r.run(d, "commit", "-m", "Change the file")
	r.wantRC("no settings file", 0)
	r.wantOut("no settings file", "vcs: check doctor: skipped (no .claude/settings.json)")

	// A settings file that lacks the deny list gets a warning, and the commit goes on.
	r.write(filepath.Join(d, ".claude", "settings.json"), `{"permissions":{"deny":["Bash(gh *)"]}}`, 0o644)
	r.appendTo(filepath.Join(d, "file.txt"), "three\n")
	r.git(d, "add", "-A")
	before := r.head(d)
	r.run(d, "commit", "-m", "Change the file again")
	r.wantRC("bad settings", 0)
	r.wantOut("bad settings", "vcs: warning: doctor: deny-fj: add to permissions.deny in .claude/settings.json: Bash(fj), Bash(fj *)")
	r.wantOut("bad settings", "vcs: warning: doctor: guard-hook-registered:")
	r.wantOut("bad settings", "vcs: warning: check doctor:")
	r.wantOut("bad settings", "check prose: ok")
	r.check("bad settings: committed", r.head(d) != before, "no commit")

	// A good settings file passes, and the commit goes through.
	src, err := os.ReadFile(filepath.Join("..", "doctor", "testdata", "good", "claude-settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.write(filepath.Join(d, ".claude", "settings.json"), string(src), 0o644)
	r.write(filepath.Join(d, ".claude", "hooks", "vcs-guard.sh"), "#!/bin/sh\n", 0o755)
	r.git(d, "add", "-A")
	before = r.head(d)
	r.run(d, "commit", "-m", "Add the settings")
	r.wantRC("good settings", 0)
	r.wantOut("good settings", "vcs: check doctor: ok")
	r.check("good settings: committed", r.head(d) != before, "no commit")
}
