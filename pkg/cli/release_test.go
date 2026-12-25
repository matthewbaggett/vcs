package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// relFake holds releases in memory, and keeps each write in log.
type relFake struct {
	fake
	releases  []forge.Release
	log       []string
	listErr   error
	writeErr  error
	uploadErr error
	deleteErr error
	tagErr    error
	rename    string // the name that the host gives to an uploaded file
}

func (f *relFake) ReleaseList(_ context.Context, limit int) ([]forge.Release, error) {
	out := f.releases
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, f.listErr
}

func (f *relFake) ReleaseCreate(_ context.Context, in forge.NewRelease) (forge.Release, error) {
	f.log = append(f.log, "create "+in.Tag+" title="+in.Title+" target="+in.Target+
		" draft="+strconv.FormatBool(in.Draft)+" pre="+strconv.FormatBool(in.Prerelease)+" body="+in.Body)
	return forge.Release{ID: 9, Tag: in.Tag, URL: "u/" + in.Tag}, f.writeErr
}

func (f *relFake) ReleaseEdit(_ context.Context, id int64, in forge.ReleaseEdit) (forge.Release, error) {
	s := "edit " + strconv.FormatInt(id, 10)
	for name, p := range map[string]*string{"title": in.Title, "body": in.Body, "target": in.Target} {
		if p != nil {
			s += " " + name + "=" + strings.SplitN(*p, "\n", 2)[0]
		}
	}
	if in.Draft != nil {
		s += " draft=" + strconv.FormatBool(*in.Draft)
	}
	if in.Prerelease != nil {
		s += " pre=" + strconv.FormatBool(*in.Prerelease)
	}
	f.log = append(f.log, s)
	return forge.Release{ID: id, URL: "u/edited"}, f.writeErr
}

func (f *relFake) ReleaseDelete(_ context.Context, id int64) error {
	f.log = append(f.log, "delete "+strconv.FormatInt(id, 10))
	return f.writeErr
}

func (f *relFake) ReleaseAssetUpload(_ context.Context, rel forge.Release, name string, r io.Reader, size int64) (forge.ReleaseAsset, error) {
	b, _ := io.ReadAll(r)
	f.log = append(f.log, "upload "+strconv.FormatInt(rel.ID, 10)+" "+name+" "+strconv.FormatInt(size, 10)+" "+string(b))
	if f.rename != "" {
		name = f.rename
	}
	return forge.ReleaseAsset{ID: 1, Name: name, URL: "d/" + name}, f.uploadErr
}

func (f *relFake) ReleaseAssetDelete(_ context.Context, rel, asset int64) error {
	f.log = append(f.log, "drop "+strconv.FormatInt(rel, 10)+" "+strconv.FormatInt(asset, 10))
	return f.deleteErr
}

func (f *relFake) ReleaseTagDelete(_ context.Context, tag string) error {
	f.log = append(f.log, "untag "+tag)
	return f.tagErr
}

func relHost() *relFake {
	return &relFake{releases: []forge.Release{
		{ID: 2, Tag: "v2", Title: "Two", Draft: true, Created: "c2", URL: "u/v2"},
		{ID: 1, Tag: "v1", Title: "One", Body: "Line one\r\nLine two\n", Created: "c1", Published: "p1", URL: "u/v1",
			Assets: []forge.ReleaseAsset{{ID: 5, Name: "a.tgz", Size: 3, URL: "d/a.tgz"}}},
		{ID: 3, Tag: "two", Prerelease: true, Created: "c3"},
		{ID: 4, Tag: "two", Created: "c4"},
	}}
}

func releaseTestFiles(t *testing.T) (a, b string) {
	t.Helper()
	dir := t.TempDir()
	a, b = filepath.Join(dir, "a.tgz"), filepath.Join(dir, "b.tgz")
	for path, text := range map[string]string{a: "AAA", b: "BB"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return a, b
}

func TestReleaseReads(t *testing.T) {
	code, out, _ := run(t, relHost(), nil, true, "release", "list", "--limit", "2")
	if code != ExitOK || out != "v2\tdraft\tTwo\tc2\t0\tu/v2\nv1\tpublished\tOne\tp1\t1\tu/v1\n" {
		t.Errorf("list: %d %q", code, out)
	}
	code, out, _ = run(t, relHost(), nil, true, "release", "view", "v1")
	if code != ExitOK || out != "v1\tpublished\tOne\tp1\t1\tu/v1\nasset\ta.tgz\t3\td/a.tgz\n\nLine one\nLine two\n" {
		t.Errorf("view: %d %q", code, out)
	}
	for tag, want := range map[string]string{"nope": "no release has the tag", "two": "2 releases have the tag"} {
		for _, verb := range []string{"view", "delete"} {
			f := relHost()
			code, _, errs := run(t, f, nil, true, "release", verb, tag)
			if code != ExitFail || !strings.Contains(errs, want) || len(f.log) != 0 {
				t.Errorf("%s %s: %d %q %v", verb, tag, code, errs, f.log)
			}
		}
	}
}

func TestReleaseCreate(t *testing.T) {
	a, b := releaseTestFiles(t)
	f := relHost()
	code, out, errs := run(t, f, nil, true, "release", "create", "v3", a, b, "--body", "New things.", "--target", "main", "--prerelease")
	want := []string{"create v3 title=v3 target=main draft=true pre=true", "upload 9 a.tgz 3 AAA", "upload 9 b.tgz 2 BB", "edit 9 draft=false"}
	if code != ExitOK || len(f.log) != 4 || !strings.HasPrefix(f.log[0], want[0]+" body=New things.") || !slices.Equal(f.log[1:], want[1:]) {
		t.Errorf("with files: %d %q %q", code, errs, f.log)
	}
	if out != "uploaded\ta.tgz\td/a.tgz\nuploaded\tb.tgz\td/b.tgz\ncreated\tv3\tu/edited\n" {
		t.Errorf("rows: %q", out)
	}
	f = relHost()
	code, out, _ = run(t, f, nil, true, "release", "create", "v3", "--title", "Three")
	if code != ExitOK || out != "created\tv3\tu/v3\n" || !slices.Equal(f.log, []string{"create v3 title=Three target= draft=false pre=false body="}) {
		t.Errorf("no files: %d %q %q", code, out, f.log)
	}
	f = relHost()
	if code, _, _ := run(t, f, nil, true, "release", "create", "v3", a, "--draft"); code != ExitOK || len(f.log) != 2 || !strings.Contains(f.log[0], "draft=true") {
		t.Errorf("draft: %d %q", code, f.log)
	}
	f = relHost()
	code, _, errs = run(t, f, nil, true, "release", "create", "v1")
	if code != ExitFail || !strings.Contains(errs, "exists") || len(f.log) != 0 {
		t.Errorf("existing: %d %q %q", code, errs, f.log)
	}
	f = relHost()
	f.uploadErr = errors.New("broken pipe")
	code, out, errs = run(t, f, nil, true, "release", "create", "v3", a, b)
	if code != ExitFail || out != "" || !strings.Contains(errs, "stays a draft") || len(f.log) != 2 {
		t.Errorf("failed upload: %d %q %q %q", code, out, errs, f.log)
	}
}

func TestReleaseEditAndDelete(t *testing.T) {
	for args, want := range map[string]string{
		"--publish --stable":   "edit 1 draft=false pre=false",
		"--draft --prerelease": "edit 1 draft=true pre=true",
		"--title=New":          "edit 1 title=New",
		"--target=main":        "edit 1 target=main",
		"--body=Text":          "edit 1 body=Text",
	} {
		f := relHost()
		code, out, errs := run(t, f, nil, true, append([]string{"release", "edit", "v1"}, strings.Fields(args)...)...)
		if code != ExitOK || out != "edited\tv1\tu/edited\n" || len(f.log) != 1 || !strings.HasPrefix(f.log[0], want) {
			t.Errorf("%s: %d %q %q %q", args, code, out, errs, f.log)
		}
	}
	f := relHost()
	code, out, _ := run(t, f, nil, true, "release", "delete", "v1")
	if code != ExitOK || out != "deleted\tv1\n" || !slices.Equal(f.log, []string{"delete 1"}) {
		t.Errorf("delete: %d %q %q", code, out, f.log)
	}
}

func TestReleaseUpload(t *testing.T) {
	a, b := releaseTestFiles(t)
	f := relHost()
	code, _, errs := run(t, f, nil, true, "release", "upload", "v1", b, a)
	if code != ExitFail || !strings.Contains(errs, "--replace") || len(f.log) != 0 {
		t.Errorf("same name: %d %q %q", code, errs, f.log)
	}
	f = relHost()
	code, out, _ := run(t, f, nil, true, "release", "upload", "v1", a, b, "--replace")
	if code != ExitOK || out != "replaced\ta.tgz\td/a.tgz\nuploaded\tb.tgz\td/b.tgz\n" ||
		!slices.Equal(f.log, []string{"drop 1 5", "upload 1 a.tgz 3 AAA", "upload 1 b.tgz 2 BB"}) {
		t.Errorf("replace: %d %q %q", code, out, f.log)
	}
	f = relHost()
	f.uploadErr = errors.New("broken pipe")
	if code, _, errs := run(t, f, nil, true, "release", "upload", "v1", a, "--replace"); code != ExitFail || !strings.Contains(errs, "is gone") {
		t.Errorf("failed replace: %d %q", code, errs)
	}
	f = relHost()
	f.deleteErr = errors.New("no")
	if code, _, errs := run(t, f, nil, true, "release", "upload", "v1", a, "--replace"); code != ExitFail || len(f.log) != 1 || !strings.Contains(errs, "removal") {
		t.Errorf("failed removal: %d %q %q", code, errs, f.log)
	}
	f = relHost()
	f.rename = "a-1.tgz"
	if code, _, errs := run(t, f, nil, true, "release", "upload", "v2", a); code != ExitOK || !strings.Contains(errs, "named the file a-1.tgz") {
		t.Errorf("rename: %d %q", code, errs)
	}
}

func TestReleaseUsageAndErrors(t *testing.T) {
	a, _ := releaseTestFiles(t)
	dir := filepath.Dir(a)
	empty, link := filepath.Join(dir, "empty"), filepath.Join(dir, "link")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"list", "x"}, {"list", "--limit", "x"}, {"list", "--replace"}, {"view"}, {"view", "v1", "--draft"},
		{"delete"}, {"create"}, {"create", "-x"}, {"create", "a..b"}, {"create", "a b"}, {"create", "v3", "--publish"},
		{"create", "v3", "--body", "a", "--body-file", "b"}, {"create", "v3", "--body-file", dir + "/none"},
		{"create", "v3", dir + "/none"}, {"create", "v3", empty}, {"create", "v3", link}, {"create", "v3", dir},
		{"create", "v3", a, a}, {"edit", "v1"}, {"edit", "v1", "--draft", "--publish"},
		{"edit", "v1", "--prerelease", "--stable"}, {"edit", "v1", "--draft=false"}, {"upload", "v1"}, {"upload", "v1", empty},
	} {
		f := relHost()
		if code, _, errs := run(t, f, nil, true, append([]string{"release"}, args...)...); code != ExitUsage || len(f.log) != 0 {
			t.Errorf("%v: %d %q %q", args, code, errs, f.log)
		}
	}
	f := relHost()
	credit := "Co-Authored-" + "By: Claude <noreply@anthropic.com>"
	if code, _, _ := run(t, f, nil, true, "release", "create", "v3", "--body", credit); code != ExitLint || len(f.log) != 0 {
		t.Errorf("credit: %d %q", code, f.log)
	}
	if code, _, _ := run(t, fake{}, nil, true, "release", "list"); code != ExitUnavailable {
		t.Errorf("no driver: %d", code)
	}
	for _, args := range [][]string{{"list"}, {"view", "v1"}} {
		f := relHost()
		f.listErr = errors.New("down")
		if code, _, _ := run(t, f, nil, true, append([]string{"release"}, args...)...); code != ExitFail {
			t.Errorf("%v: %d", args, code)
		}
	}
	for _, args := range [][]string{{"create", "v3"}, {"edit", "v1", "--publish"}, {"delete", "v1"}} {
		f := relHost()
		f.writeErr = errors.New("no")
		if code, out, _ := run(t, f, nil, true, append([]string{"release"}, args...)...); code != ExitFail || out != "" {
			t.Errorf("%v: %d %q", args, code, out)
		}
	}
}

func TestReleaseDeleteWithTag(t *testing.T) {
	// Each release of the tag goes, then the tag. A tag with no release still goes.
	for tag, want := range map[string][]string{"two": {"delete 3", "delete 4", "untag two"}, "nope": {"untag nope"}} {
		f := relHost()
		code, out, errs := run(t, f, nil, true, "release", "delete", tag, "--with-tag")
		if code != ExitOK || out != "deleted\t"+tag+"\n" || !slices.Equal(f.log, want) {
			t.Errorf("%s: %d %q %q %v", tag, code, out, errs, f.log)
		}
	}
	// A release that another run removed first is no error.
	f := relHost()
	f.writeErr = forge.ErrNotFound
	if code, _, errs := run(t, f, nil, true, "release", "delete", "v1", "--with-tag"); code != ExitOK {
		t.Errorf("gone release: %d %q", code, errs)
	}
	for name, breakIt := range map[string]func(*relFake){
		"list":   func(f *relFake) { f.listErr = errors.New("no list") },
		"delete": func(f *relFake) { f.writeErr = errors.New("no delete") },
		"tag":    func(f *relFake) { f.tagErr = errors.New("no untag") },
	} {
		f := relHost()
		breakIt(f)
		if code, out, _ := run(t, f, nil, true, "release", "delete", "v1", "--with-tag"); code != ExitFail || out != "" {
			t.Errorf("%s: %d %q", name, code, out)
		}
	}
	for _, args := range [][]string{{"release", "delete", "a/../b", "--with-tag"}, {"release", "view", "v1", "--with-tag"}} {
		f := relHost()
		if code, _, _ := run(t, f, nil, true, args...); code != ExitUsage || len(f.log) != 0 {
			t.Errorf("%v: %d %v", args, code, f.log)
		}
	}
}

func TestReleaseNoTrace(t *testing.T) {
	for _, args := range [][]string{{"create", "v3"}, {"edit", "v1"}} {
		f := relHost()
		all := append([]string{"release"}, append(args, "--body", "Text", "--no-trace")...)
		if code, _, errs := run(t, f, nil, true, all...); code != ExitOK || strings.Contains(f.log[0], "trace") {
			t.Errorf("%v: %d %q %q", args, code, errs, f.log)
		}
	}
}
