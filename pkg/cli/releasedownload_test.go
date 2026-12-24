package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// dlFake is a release host that can also send the content of a file.
type dlFake struct {
	relFake
	content map[string]string
	fail    string // the name of the file whose download stops halfway
	during  func() // runs in the middle of a download
}

func (f *dlFake) ReleaseAssetGet(_ context.Context, a forge.ReleaseAsset, w io.Writer) (int64, error) {
	f.log = append(f.log, "get "+a.Name)
	if a.Name == f.fail {
		_, _ = io.WriteString(w, "hal")
		return 3, errors.New("broken pipe")
	}
	if f.during != nil {
		f.during()
	}
	n, err := io.WriteString(w, f.content[a.Name])
	return int64(n), err
}

func dlHost(names ...string) *dlFake {
	f := &dlFake{content: map[string]string{}}
	rel := forge.Release{ID: 1, Tag: "v1"}
	for i, name := range names {
		f.content[name] = "data " + name
		rel.Assets = append(rel.Assets, forge.ReleaseAsset{ID: int64(i), Name: name, Size: int64(len(f.content[name]))})
	}
	f.releases = []forge.Release{rel}
	return f
}

func folder(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Name()+"="+string(b))
	}
	return out
}

func TestReleaseDownload(t *testing.T) {
	dir := t.TempDir()
	code, out, errs := run(t, dlHost("a.tgz", "b.txt"), nil, true, "release", "download", "v1", "--dir", dir)
	a, b := filepath.Join(dir, "a.tgz"), filepath.Join(dir, "b.txt")
	if code != ExitOK || out != a+"\t10\n"+b+"\t10\n" {
		t.Errorf("all: %d %q %q", code, out, errs)
	}
	if got := folder(t, dir); !slices.Equal(got, []string{"a.tgz=data a.tgz", "b.txt=data b.txt"}) {
		t.Errorf("files: %q", got)
	}

	dir = t.TempDir()
	code, _, _ = run(t, dlHost("a.tgz", "b.txt"), nil, true, "release", "download", "v1", "b.txt", "--dir", dir)
	if got := folder(t, dir); code != ExitOK || !slices.Equal(got, []string{"b.txt=data b.txt"}) {
		t.Errorf("one: %d %q", code, got)
	}
}

func TestReleaseDownloadExistingFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := dlHost("a.tgz", "b.txt")
	code, _, errs := run(t, f, nil, true, "release", "download", "v1", "--dir", dir)
	if got := folder(t, dir); code != ExitFail || !strings.Contains(errs, "--replace") || len(f.log) != 0 || !slices.Equal(got, []string{"b.txt=old"}) {
		t.Errorf("no flag: %d %q %q %q", code, errs, f.log, got)
	}
	code, _, errs = run(t, f, nil, true, "release", "download", "v1", "b.txt", "--dir", dir, "--replace")
	if got := folder(t, dir); code != ExitOK || !slices.Equal(got, []string{"b.txt=data b.txt"}) {
		t.Errorf("replace: %d %q %q", code, errs, got)
	}

	// A file that appears during the download stays as it is.
	dir = t.TempDir()
	f = dlHost("a.tgz")
	f.during = func() { _ = os.WriteFile(filepath.Join(dir, "a.tgz"), []byte("new"), 0o600) }
	code, _, _ = run(t, f, nil, true, "release", "download", "v1", "--dir", dir)
	if got := folder(t, dir); code != ExitFail || !slices.Equal(got, []string{"a.tgz=new"}) {
		t.Errorf("race: %d %q", code, got)
	}

	// A folder with the name of the file stops the command, with --replace too.
	dir = t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "a.tgz"), 0o700); err != nil {
		t.Fatal(err)
	}
	code, _, errs = run(t, dlHost("a.tgz"), nil, true, "release", "download", "v1", "--dir", dir, "--replace")
	if code != ExitFail || !strings.Contains(errs, "is a folder") {
		t.Errorf("folder: %d %q", code, errs)
	}
}

func TestReleaseDownloadLeavesNoPartOfAFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.tgz"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := dlHost("a.tgz")
	f.fail = "a.tgz"
	code, _, errs := run(t, f, nil, true, "release", "download", "v1", "--dir", dir, "--replace")
	if got := folder(t, dir); code != ExitFail || !strings.Contains(errs, "broken pipe") || !slices.Equal(got, []string{"a.tgz=old"}) {
		t.Errorf("stopped: %d %q %q", code, errs, got)
	}

	dir = t.TempDir()
	f = dlHost("a.tgz")
	f.releases[0].Assets[0].Size = 99
	code, _, errs = run(t, f, nil, true, "release", "download", "v1", "--dir", dir)
	if got := folder(t, dir); code != ExitFail || !strings.Contains(errs, "99") || len(got) != 0 {
		t.Errorf("wrong size: %d %q %q", code, errs, got)
	}
}

func TestReleaseDownloadRefusals(t *testing.T) {
	for _, name := range []string{"..", ".", "", "../x", "a/b", `a\b`, "/etc/passwd", "c:x", "a\nb"} {
		dir := t.TempDir()
		f := dlHost("ok.txt", name)
		code, _, errs := run(t, f, nil, true, "release", "download", "v1", "--dir", dir)
		if got := folder(t, dir); code != ExitFail || !strings.Contains(errs, "not safe") || len(f.log) != 0 || len(got) != 0 {
			t.Errorf("%q: %d %q %q %q", name, code, errs, f.log, got)
		}
	}

	dir := t.TempDir()
	for want, c := range map[string]struct {
		f    *dlFake
		args []string
	}{
		`no file "nope"`:       {dlHost("a"), []string{"v1", "nope"}},
		"has no file":          {dlHost(), []string{"v1"}},
		"two files":            {dlHost("a", "a"), []string{"v1"}},
		"no release has":       {dlHost("a"), []string{"v2"}},
		"usage: vcs release d": {dlHost("a"), []string{"v1", "a", "more"}},
	} {
		code, _, errs := run(t, c.f, nil, true, append(append([]string{"release", "download"}, c.args...), "--dir", dir)...)
		if code == ExitOK || !strings.Contains(errs, want) || len(c.f.log) != 0 {
			t.Errorf("%s: %d %q %q", want, code, errs, c.f.log)
		}
	}
	for _, args := range [][]string{
		{"release", "download", "v1"},
		{"release", "download", "v1", "--dir", filepath.Join(dir, "none")},
		{"release", "view", "v1", "--dir", dir},
	} {
		if code, _, _ := run(t, dlHost("a"), nil, true, args...); code != ExitUsage {
			t.Errorf("%q: %d", args, code)
		}
	}

	// A driver with no download exits 69.
	code, _, errs := run(t, relHost(), nil, true, "release", "download", "v1", "--dir", dir)
	if code != ExitUnavailable || !strings.Contains(errs, "no release download") {
		t.Errorf("no download: %d %q", code, errs)
	}
}
