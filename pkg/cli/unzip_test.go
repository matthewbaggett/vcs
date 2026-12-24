package cli

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zipOf builds a zip archive. A name that ends in "/" is a folder.
func zipOf(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func unzipFake(t *testing.T, files map[string]string) fake {
	f := artFake()
	f.artData = zipOf(t, files)
	return f
}

func TestCIArtifactGetUnzip(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	f := unzipFake(t, map[string]string{"a.txt": "A", "videos/": "", "videos/one.webm": "V"})
	code, out, errs := run(t, f, nil, true, "ci", "artifact", "get", "9", "coverage", "--unzip")
	if code != 0 || !strings.HasPrefix(out, "coverage\t") {
		t.Fatalf("unzip: %d %q %q", code, out, errs)
	}
	for name, want := range map[string]string{"coverage/a.txt": "A", "coverage/videos/one.webm": "V"} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
			t.Errorf("%s = %q, %v", name, b, err)
		}
	}
	// The command keeps the folder only. It removes the temporary zip.
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Errorf("entries = %v", ents)
	}
	// A folder that exists stops the command.
	if code, _, _ := run(t, f, nil, true, "ci", "artifact", "get", "9", "coverage", "--unzip"); code != ExitFail {
		t.Errorf("exists: %d", code)
	}
	// -o names the new folder.
	target := filepath.Join(dir, "elsewhere")
	if code, out, _ := run(t, f, nil, true, "ci", "artifact", "get", "9", "coverage", "--unzip", "-o", target); code != 0 || !strings.HasPrefix(out, target+"\t") {
		t.Errorf("-o: %d %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(target, "a.txt")); string(b) != "A" {
		t.Errorf("-o file = %q", b)
	}
}

func TestCIArtifactGetAllUnzip(t *testing.T) {
	dir := t.TempDir()
	f := unzipFake(t, map[string]string{"r.txt": "R"})
	code, out, _ := run(t, f, nil, true, "ci", "artifact", "get", "9", "--all", "-o", dir, "--unzip")
	if code != 0 || !strings.HasPrefix(out, filepath.Join(dir, "coverage")+"\t") {
		t.Fatalf("all: %d %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "coverage", "r.txt")); string(b) != "R" {
		t.Errorf("file = %q", b)
	}
}

func TestCIArtifactGetUnzipRefusesBadArchives(t *testing.T) {
	for name, data := range map[string]string{
		"not a zip": "ZIP",
		"escape":    zipOf(t, map[string]string{"../evil.txt": "x"}),
		"absolute":  zipOf(t, map[string]string{"/evil.txt": "x"}),
	} {
		dir := t.TempDir()
		t.Chdir(dir)
		f := artFake()
		f.artData = data
		if code, _, _ := run(t, f, nil, true, "ci", "artifact", "get", "9", "coverage", "--unzip"); code != ExitFail {
			t.Errorf("%s: exit %d", name, code)
		}
		if ents, _ := os.ReadDir(dir); len(ents) != 0 {
			t.Errorf("%s: left %v", name, ents)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "evil.txt")); err == nil {
			t.Errorf("%s: wrote outside the folder", name)
		}
	}
}

func TestUnzipNewRefusesLinks(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "link"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = zw.Close()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(src, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := unzipNew(src, filepath.Join(dir, "out")); err == nil {
		t.Error("a link entry gave no error")
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); err == nil {
		t.Error("the folder stayed after the error")
	}
}
