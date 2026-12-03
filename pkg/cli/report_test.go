package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
		self string
		want int
	}{
		{"write needs a file", []string{"docs", "report", "--write"}, "x", ExitUsage},
		{"two files", []string{"docs", "report", "a", "b"}, "x", ExitUsage},
		{"write and check", []string{"docs", "report", "a", "--write", "--check"}, "x", ExitUsage},
		{"no own file", []string{"docs", "report"}, "", ExitUnavailable},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		code := Run(t.Context(), c.args, Env{Stdout: &out, Stderr: &errOut, Self: c.self, Getenv: os.Getenv})
		if code != c.want {
			t.Errorf("%s: exit %d, want %d\n%s", c.name, code, c.want, errOut.String())
		}
	}
}

// A report runs the real binary. It writes a baseline, then finds no change against it, then
// finds a change against a baseline that differs.
func TestReportWritesAndComparesABaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "vcs")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/vcs").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	run := func(args ...string) (int, string) {
		var out, errOut strings.Builder
		code := Run(t.Context(), append([]string{"docs", "report"}, args...), Env{Stdout: &out, Stderr: &errOut, Self: bin, Getenv: os.Getenv})
		return code, out.String() + errOut.String()
	}
	base := filepath.Join(dir, "baseline.md")
	if code, out := run(base, "--write"); code != ExitOK || !strings.Contains(out, base) {
		t.Fatalf("write: exit %d: %s", code, out)
	}
	if code, out := run(base, "--check"); code != ExitOK || !strings.Contains(out, "No change.") {
		t.Fatalf("check against itself: exit %d: %s", code, out)
	}
	b, _ := os.ReadFile(base)
	edited := strings.Replace(string(b), "Exit code: 0", "Exit code: 9", 1)
	if err := os.WriteFile(base, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := run(base, "--check")
	if code != ExitFail || !strings.Contains(out, "- Changed exit code: Version (9 to 0)") {
		t.Fatalf("check against an edited baseline: exit %d: %s", code, out)
	}
	if code, out := run(filepath.Join(dir, "missing.md")); code != ExitOK || strings.Contains(out, "Changes from") {
		t.Fatalf("a missing baseline: exit %d: %s", code, out)
	}
}
