package hooks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// fakeHK puts a shell script named hk alone on PATH.
func fakeHK(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	write(t, filepath.Join(bin, "hk"), "#!/bin/sh\n"+script, 0o755)
	t.Setenv("PATH", bin)
}

func project(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "hk.pkl"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "hk.pkl"), string(b), 0o644)
	return root
}

func TestLoadHKReadsThePlan(t *testing.T) {
	// The fake waits for input, so the test stops responding if stdin stays open. It fails if HK_SKIP_HOOK
	// reaches it.
	fakeHK(t, `read -r line
[ -z "$HK_SKIP_HOOK" ] || exit 7
case "$2" in
commit-msg) echo "Error: Hook 'commit-msg' not found" >&2; exit 1 ;;
*) echo '{"steps":[{"name":"'"$2"'-step"}]}' ;;
esac
`)
	t.Setenv("HK_SKIP_HOOK", "pre-commit")
	got, err := LoadHK(context.Background(), project(t))
	if err != nil {
		t.Fatal(err)
	}
	want := &HK{Source: "hk", Hooks: []Hook{
		{Name: "pre-commit", Steps: []string{"pre-commit-step"}},
		{Name: "pre-push", Steps: []string{"pre-push-step"}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadHKNotRun(t *testing.T) {
	wantScan := &HK{Source: "scan", Hooks: []Hook{
		{Name: "pre-commit", Steps: []string{}},
		{Name: "pre-push", Steps: []string{}},
	}, Steps: []string{"shell", "always", "yaml", "tests"}}

	for name, script := range map[string]string{
		"hk fails":        "echo boom >&2; exit 1\n",
		"plan not JSON":   "echo nonsense\n",
		"hk is not there": "",
	} {
		t.Run(name, func(t *testing.T) {
			if script == "" {
				t.Setenv("PATH", t.TempDir())
			} else {
				fakeHK(t, script)
			}
			got, err := LoadHK(context.Background(), project(t))
			if !errors.Is(err, ErrNotRun) || !reflect.DeepEqual(got, wantScan) {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestLoadHKWithNoFile(t *testing.T) {
	got, err := LoadHK(context.Background(), t.TempDir())
	if got != nil || err != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestFiles(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".githooks", "pre-commit"), "", 0o755)
	write(t, filepath.Join(root, ".githooks", "pre-push.sample"), "", 0o755)
	write(t, filepath.Join(root, ".githooks", "notes"), "", 0o644)
	write(t, filepath.Join(root, "scripts", "vcs-checks.sh"), "", 0o755)
	got, err := Files(root, ".githooks")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".githooks/pre-commit", "scripts/vcs-checks.sh"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if got, err := Files(t.TempDir(), ""); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v, %v", got, err)
	}
}

func TestFindHKPrefersTheMisePin(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "hk"), "#!/bin/sh\n", 0o755)
	write(t, filepath.Join(bin, "mise"), "#!/bin/sh\necho /pinned/hk\n", 0o755)
	t.Setenv("PATH", bin)
	if got, ok := findHK(context.Background(), t.TempDir()); !ok || got != "/pinned/hk" {
		t.Fatalf("got %q, %v", got, ok)
	}
}

func TestReason(t *testing.T) {
	err := errors.New("exit status 1")
	if got := reason("Error: a\n\nCaused by:\n  b\n\nLocation:\n  x.rs:1\n", err); got != "Error: a Caused by: b" {
		t.Fatalf("got %q", got)
	}
	if got := reason("", err); got != "exit status 1" {
		t.Fatalf("got %q", got)
	}
}
