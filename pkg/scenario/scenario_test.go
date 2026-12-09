package scenario

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var bin string

// TestMain builds the binary once. The tests run it, so they check the real exit codes.
func TestMain(m *testing.M) {
	if _, err := exec.LookPath("git"); err != nil {
		fmt.Println("git is not installed. Skipping.")
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "vcs-scenario-bin")
	if err != nil {
		fmt.Println(err)
		os.Exit(2)
	}
	bin = filepath.Join(dir, "vcs")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/vcs").CombinedOutput(); err != nil {
		fmt.Printf("build: %v\n%s", err, out)
		os.Exit(2)
	}
	code := m.Run()
	_ = os.RemoveAll(dir) // best effort, the process exits next
	os.Exit(code)
}

// The offline tier. Each step runs the built binary on a throwaway repository with a local bare
// remote. A step passes when it exits with the wanted code and prints the wanted text.
func TestOfflineVerbs(t *testing.T) {
	steps := Steps()
	titles := map[string]bool{}
	for _, s := range steps {
		if titles[s.Title] {
			t.Fatalf("two steps share the title %q", s.Title)
		}
		titles[s.Title] = true
	}
	results, err := Run(bin, steps)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != len(steps) {
		t.Fatalf("ran %d steps of %d", len(results), len(steps))
	}
	for _, r := range results {
		t.Run(r.Title, func(t *testing.T) {
			if r.Code != r.Exit {
				t.Errorf("%s: exit %d, want %d\nstdout: %s\nstderr: %s", r.Display(), r.Code, r.Exit, r.Stdout, r.Stderr)
			}
			if r.Want != "" && !strings.Contains(r.Stdout+r.Stderr, r.Want) {
				t.Errorf("%s: the output lacks %q\nstdout: %s\nstderr: %s", r.Display(), r.Want, r.Stdout, r.Stderr)
			}
		})
	}
}

// No step may leave the machine. A step that reaches a host would fail here, because the host
// name of the scenario does not exist, and the origin of the repository is never fetched.
func TestNoStepReachesTheNetwork(t *testing.T) {
	results, err := Run(bin, Steps())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		for _, bad := range []string{"no such host", "dial tcp", "Could not resolve host", "connection refused"} {
			if strings.Contains(r.Stdout+r.Stderr, bad) {
				t.Errorf("%s: reached for the network: %s%s", r.Title, r.Stdout, r.Stderr)
			}
		}
	}
}

// Two runs must give the same report, or the baseline would show a change on each run.
func TestReportIsStable(t *testing.T) {
	a, err := Run(bin, Steps())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Run(bin, Steps())
	if err != nil {
		t.Fatal(err)
	}
	if Body(a) != Body(b) {
		t.Fatalf("two runs differ:\n%s\n---\n%s", Body(a), Body(b))
	}
	if got := Changes(Body(a), b); got != NoChange {
		t.Errorf("a report against itself: %q", got)
	}
}

func res(title string, code int, out string) Result {
	return Result{Step: Step{Title: title, Args: []string{"x"}}, Code: code, Stdout: out}
}

func TestChangesMarksEachKind(t *testing.T) {
	base := Body([]Result{res("Same", 0, "a"), res("moved", 0, "a"), res("louder", 0, "a"), res("gone", 0, "a")})
	now := []Result{res("Same", 0, "a"), res("moved", 1, "a"), res("louder", 0, "b"), res("fresh", 0, "")}
	got := Changes(base, now)
	for _, want := range []string{
		"- New step: fresh (exit code 0)",
		"- Changed exit code: moved (0 to 1)",
		"- Changed output: louder",
		"- Removed step: gone",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the changes lack %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Same") {
		t.Errorf("an equal step shows as a change:\n%s", got)
	}
}

func TestReportPutsChangesFirst(t *testing.T) {
	doc := Report([]Result{res("one", 0, "x")}, Body([]Result{res("one", 0, "y")}))
	i, j := strings.Index(doc, "## Changes from the baseline"), strings.Index(doc, "## Steps")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("the changes must come before the steps:\n%s", doc)
	}
	if !strings.Contains(doc, "- Changed output: one") {
		t.Errorf("no change shown:\n%s", doc)
	}
	if strings.Contains(Report([]Result{res("one", 0, "x")}, ""), "Changes from") {
		t.Error("a report with no baseline shows a changes part")
	}
}

func TestMaskHashesCoversLetterOnlyHash(t *testing.T) {
	known := func() []string {
		return []string{"dbdbbeb1234567890abcdef1234567890abcdefa", "fedcbaffedcbaf0000000000000000000000000000"}
	}
	got := maskHashes("[fix/one dbdbbeb] add; a decade; fedcbaf ok; a1b2c3d", known)
	want := "[fix/one <sha>] add; a decade; <sha> ok; <sha>"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMaskHashesAsksOnlyForLetterOnlyMatches(t *testing.T) {
	calls := 0
	count := func() []string { calls++; return nil }
	maskHashes("commit a1b2c3d4", count)
	if calls != 0 {
		t.Errorf("hashes called %d times for a text with a digit hash", calls)
	}
}
