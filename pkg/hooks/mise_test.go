package hooks

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestLoadMiseReadsToolsAndTasks(t *testing.T) {
	m, err := LoadMise(filepath.Join("testdata", "mise"))
	if err != nil {
		t.Fatal(err)
	}
	wantTools := []Tool{
		{Name: "go", Key: "go", Version: "1.27.3"},
		{Name: "golangci-lint", Key: "go:example.com/cmd/golangci-lint", Version: "2"},
		{Name: "hk", Key: "hk", Version: "2.13.0"},
		{Name: "vcs", Key: "http:vcs", Version: "0.0.10"},
	}
	wantTasks := []Task{
		{Name: "check", Commands: []string{"go vet ./...", "go test ./..."}},
		{Name: "hooks", Commands: []string{"hk install"}},
		{Name: "lint", Commands: []string{"golangci-lint run ./..."}},
	}
	if m.File != "mise.toml" || !reflect.DeepEqual(m.Tools, wantTools) || !reflect.DeepEqual(m.Tasks, wantTasks) {
		t.Fatalf("got %+v", m)
	}
}

func TestLoadMiseFails(t *testing.T) {
	root := t.TempDir()
	if _, err := LoadMise(root); !errors.Is(err, ErrNoMise) {
		t.Fatalf("no file: got %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".mise.toml"), []byte("[tools"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMise(root); err == nil || errors.Is(err, ErrNoMise) {
		t.Fatalf("bad file: got %v", err)
	}
}

func TestLocate(t *testing.T) {
	var calls []string
	f := Finder{
		OnPath: func(n string) bool { return n == "a" },
		Mise: func(args ...string) bool {
			calls = append(calls, args[0])
			return slices.Equal(args, []string{"which", "b"}) || slices.Equal(args, []string{"where", "x:c"})
		},
	}
	tools := []Tool{{Name: "a", Key: "a"}, {Name: "b", Key: "b"}, {Name: "c", Key: "x:c"}, {Name: "d", Key: "d"}}
	f.Locate(tools)
	var got []string
	for _, tl := range tools {
		got = append(got, tl.Found)
	}
	if want := []string{"path", "mise", "mise", "missing"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, c := range calls {
		if c != "which" && c != "where" {
			t.Fatalf("mise %s can install a tool", c)
		}
	}
}
