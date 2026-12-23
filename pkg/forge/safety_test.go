package forge

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestErrorMessageHidesTokens(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef01234567"
	for _, body := range []string{
		"bad header: Authorization: token " + secret,
		"Bearer " + secret,
		`{"message":"no access for access_token=` + secret + `"}`,
		`{"token": "` + secret + `"}`,
		"cookie i_like_gitea=" + secret,
		"the key ghp_" + secret + " is old",
		"github_pat_" + secret,
		strings.Repeat("x ", 90) + "token " + secret,
	} {
		if got := (&Error{Body: body}).Message(); strings.Contains(got, secret[:8]) {
			t.Errorf("%q shows %q", body, got)
		}
	}
	// A commit id and a plain reason stay.
	for _, body := range []string{"commit " + secret + " not found", "token is required", "user does not exist"} {
		if got := (&Error{Body: body}).Message(); got != body {
			t.Errorf("%q became %q", body, got)
		}
	}
}

func TestNetrcWarnsWhenOtherUsersCanReadIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file mode")
	}
	path := filepath.Join(t.TempDir(), "netrc")
	if err := os.WriteFile(path, []byte("machine h login a password b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NETRC", path)
	var out strings.Builder
	old := netrcWarn
	netrcWarn = &out
	t.Cleanup(func() { netrcWarn = old })
	for mode, warn := range map[os.FileMode]bool{0o600: false, 0o640: true, 0o604: true} {
		out.Reset()
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, password := NetrcLogin("h"); password != "b" || (out.Len() > 0) != warn {
			t.Errorf("mode %o: password %q, warning %q", mode, password, out.String())
		}
	}
}
