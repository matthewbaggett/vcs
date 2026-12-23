package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/update"
)

func TestUpdateVerb(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.0.2","assets":[]}`))
	}))
	t.Cleanup(s.Close)
	dir := t.TempDir()
	self := filepath.Join(dir, "vcs")
	if err := os.WriteFile(self, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := &update.Updater{Version: "v0.0.1", Self: self, API: s.URL, CacheDir: dir, ConfigDir: dir}
	var out, errs bytes.Buffer
	env := Env{Stdout: &out, Stderr: &errs, Getenv: func(string) string { return "" }, IsTerminal: true, Update: u}
	run := func(want int, args ...string) string {
		t.Helper()
		out.Reset()
		errs.Reset()
		if code := Run(context.Background(), append([]string{"update"}, args...), env); code != want {
			t.Errorf("update %v: %d %q %q", args, code, out.String(), errs.String())
		}
		return out.String() + errs.String()
	}

	if got := run(ExitOK, "--check"); !strings.Contains(got, "v0.0.2 is out") {
		t.Error(got)
	}
	// The release has no binary.
	run(ExitFail)
	if got := run(ExitOK, "--auto", "on"); got != "daily check on, automatic update on\n" {
		t.Error(got)
	}
	if got := run(ExitOK, "--daily", "off"); !strings.Contains(got, "needs the daily check") {
		t.Error(got)
	}
	run(ExitUsage, "--auto", "yes")
	run(ExitUsage, "--check", "--auto", "on")
	run(ExitUsage, "extra")

	u.Version = "v0.0.2"
	if got := run(ExitOK); !strings.Contains(got, "up to date") {
		t.Error(got)
	}
	u.Version = "dev-1234567"
	run(ExitFail)
	u.Version, u.Self = "v0.0.1", "/usr/bin/vcs"
	if got := run(ExitFail); !strings.Contains(got, "cannot replace") {
		t.Error(got)
	}
	u.API = "http://127.0.0.1:1"
	run(ExitFail)
	env.Update = nil
	run(ExitFail)
}
