package vault

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// ring is a keyring in memory. down refuses each call, and forgets drops what it takes.
type ring struct {
	entries       map[string]string
	down, forgets bool
}

var errDown = errors.New("no service")

func (r *ring) Get(_, user string) (string, error) {
	if v, ok := r.entries[user]; ok && !r.down {
		return v, nil
	}
	return "", errDown
}

func (r *ring) Set(_, user, secret string) error {
	if r.down {
		return errDown
	}
	if !r.forgets {
		if r.entries == nil {
			r.entries = map[string]string{}
		}
		r.entries[user] = secret
	}
	return nil
}

func (r *ring) Delete(_, user string) error {
	if r.down {
		return errDown
	}
	delete(r.entries, user)
	return nil
}

func newVault(t *testing.T, r Ring) *Vault {
	t.Helper()
	root := t.TempDir()
	return &Vault{Dir: filepath.Join(root, "config"), KeyDir: filepath.Join(root, "keys"), Ring: r}
}

func keyFiles(v *Vault) []string {
	files, _ := filepath.Glob(filepath.Join(v.KeyDir, "*.key"))
	return files
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, v *Vault, name, value string) {
	t.Helper()
	if err := v.Put(name, value, true); err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, v *Vault, name, value string) {
	t.Helper()
	got, ok, err := v.Get(name)
	if err != nil || !ok || got != value {
		t.Errorf("%s: got %q %v %v, want %q", name, got, ok, err, value)
	}
}

// A file of a newer vcs is good, so the message must not offer to delete it.
func TestANewerFileAsksForAnUpdate(t *testing.T) {
	v := newVault(t, nil)
	put(t, v, "token/a", "x")
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		t.Fatal(err)
	}
	write(t, v.Path(), strings.Replace(string(raw), `"version":1`, `"version":2`, 1))
	err = v.Put("token/b", "y", true)
	if !errors.Is(err, ErrLocked) || !strings.Contains(err.Error(), "vcs update") || strings.Contains(err.Error(), "delete") {
		t.Errorf("%v", err)
	}
}

// A read takes no lock, so it runs while a write replaces the file. Neither can fail for that.
// Windows refuses both without a second try.
func TestReadsDuringWrites(t *testing.T) {
	v := newVault(t, nil)
	put(t, v, "token/a", "x")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if value, ok, err := v.Get("token/a"); err != nil || !ok || value != "x" {
					t.Errorf("read: %q %v %v", value, ok, err)
					return
				}
			}
		})
	}
	for range 200 {
		if err := v.Put("token/b", "y", true); err != nil {
			t.Errorf("write: %v", err)
			break
		}
	}
	close(stop)
	wg.Wait()
}

func TestRoundTripInOneEncryptedFile(t *testing.T) {
	for _, r := range []*ring{{}, {down: true}, nil} {
		var v *Vault
		if r == nil {
			v = newVault(t, nil)
		} else {
			v = newVault(t, r)
		}
		if _, ok, err := v.Get("token/h"); ok || err != nil {
			t.Fatalf("empty: %v %v", ok, err)
		}
		if _, err := os.Stat(v.Dir); err == nil {
			t.Error("a read made the config directory")
		}
		put(t, v, TokenEntry("h"), "plain-token")
		put(t, v, SessionEntry("h"), "plain-cookie")
		put(t, v, TokenEntry("h"), "new-token")
		want(t, v, "token/h", "new-token")
		want(t, v, "session/h", "plain-cookie")
		if names, err := v.Names(); err != nil || !slices.Equal(names, []string{"session/h", "token/h"}) {
			t.Errorf("names %v %v", names, err)
		}
		raw, err := os.ReadFile(v.Path())
		if err != nil || bytes.Contains(raw, []byte("new-token")) || bytes.Contains(raw, []byte("plain-cookie")) || bytes.Contains(raw, []byte("token/h")) {
			t.Errorf("the file is readable: %s %v", raw, err)
		}
		if st, _ := os.Stat(v.Path()); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", st.Mode().Perm())
		}
		if r != nil && !r.down {
			if len(keyFiles(v)) != 0 || len(r.entries) != 1 || v.KeyPlace() != "the system keyring" {
				t.Errorf("keyring: %v %d %q", keyFiles(v), len(r.entries), v.KeyPlace())
			}
		} else if f := keyFiles(v); len(f) != 1 || v.KeyPlace() != f[0] {
			t.Errorf("key file: %v %q", f, v.KeyPlace())
		}

		// The last entry takes the file and its key with it.
		for _, n := range []string{"token/h", "token/h", "absent", "session/h"} {
			if err := v.Delete(n); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.Stat(v.Path()); !errors.Is(err, os.ErrNotExist) || len(keyFiles(v)) != 0 || v.KeyPlace() != "" {
			t.Errorf("left: %v %v", err, keyFiles(v))
		}
		if r != nil && len(r.entries) != 0 {
			t.Error("the key stayed in the keyring")
		}
	}
}

func TestPutWithNoFileKey(t *testing.T) {
	r := &ring{down: true}
	v := newVault(t, r)
	if err := v.Put("token/h", "t", false); !errors.Is(err, ErrNoKeyring) || !errors.Is(err, errDown) {
		t.Errorf("%v", err)
	}
	if _, err := os.Stat(v.Path()); err == nil || len(keyFiles(v)) != 0 {
		t.Error("it wrote a file")
	}
	put(t, v, "token/h", "t")
	if err := v.Put("token/h", "u", false); !errors.Is(err, ErrNoKeyring) {
		t.Errorf("over a key file: %v", err)
	}
	want(t, v, "token/h", "t")
}

// A keyring that takes a key and does not give it back is no place for the key.
func TestAKeyringThatForgets(t *testing.T) {
	v := newVault(t, &ring{forgets: true})
	put(t, v, "token/h", "t")
	want(t, v, "token/h", "t")
	if len(keyFiles(v)) != 1 {
		t.Errorf("key files %v", keyFiles(v))
	}
}

// Each old file moves into the vault on the first use, and goes away.
// An earlier vcs on the same machine reads only the old files, and the keyring. A read must
// leave them, or that vcs loses its token.
func TestAReadMovesNothing(t *testing.T) {
	v := newVault(t, nil)
	path := filepath.Join(v.Dir, "tokens", "h")
	write(t, path, "host-token\n")
	want(t, v, "token/h", "host-token")
	if _, err := v.Names(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "host-token\n" {
		t.Errorf("the old file changed: %v", err)
	}
	if _, err := os.Stat(v.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Error("a read made a vault")
	}
	if got := v.OldFile("token/h"); got != path {
		t.Errorf("old file %q", got)
	}

	// The old file is newer than an entry of the vault, so it wins, and it stays.
	put(t, v, "token/h", "in-vault")
	write(t, path, "newer\n")
	want(t, v, "token/h", "newer")
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
}

func TestMigration(t *testing.T) {
	for _, use := range []func(v *Vault) error{
		func(v *Vault) error { return v.Put("token/new", "n", true) },
		func(v *Vault) error { return v.Delete("token/absent") },
	} {
		v := newVault(t, nil)
		write(t, filepath.Join(v.Dir, "tokens", "h"), "host-token\n")
		write(t, filepath.Join(v.Dir, "tokens", "h%2Fo%2Fr"), "repo-token\n")
		write(t, filepath.Join(v.Dir, "auth.json"), "{}")
		if err := use(v); err != nil {
			t.Fatal(err)
		}
		if old := v.LegacyFiles(); len(old) != 0 {
			t.Errorf("left %v", old)
		}
		if _, err := os.Stat(filepath.Join(v.Dir, "tokens")); !errors.Is(err, os.ErrNotExist) {
			t.Error("the tokens directory is still there")
		}
		if _, err := os.Stat(filepath.Join(v.Dir, "auth.json")); err != nil {
			t.Error("a file with no secret went away")
		}
		want(t, v, "token/h", "host-token")
		want(t, v, "token/h/o/r", "repo-token")

		// An old vcs writes a file again. It is newer than the entry, so it wins.
		write(t, filepath.Join(v.Dir, "tokens", "h"), "newer\n")
		want(t, v, "token/h", "newer")
		want(t, v, "token/h/o/r", "repo-token")
	}
}

// A server name has no case, so a sign-out under another spelling removes the old file.
func TestSessionEntryIgnoresTheCaseOfAServer(t *testing.T) {
	v := newVault(t, nil)
	path := filepath.Join(v.Dir, "session.git.h.json")
	write(t, path, `{"host":"git.h","i_like_gitea":"c"}`)
	if err := v.Delete(SessionEntry("GIT.h")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("the session file is still there")
	}
}

// An earlier vcs reads its session from a file only. So a write of another entry leaves that
// file, and a write of the session itself moves it.
func TestOnlyItsOwnWriteMovesASessionFile(t *testing.T) {
	const old = `{"host":"git.h","i_like_gitea":"c"}`
	v := newVault(t, nil)
	path := filepath.Join(v.Dir, "session.git.h.json")
	write(t, path, old)
	for _, use := range []func() error{
		func() error { return v.Put("token/h", "t", true) },
		func() error { return v.Delete("token/h") },
		func() error { return v.Put("session/other.h", "o", true) },
	} {
		if err := use(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("a write of another entry moved the session file: %v", err)
		}
		want(t, v, "session/git.h", old)
	}
	put(t, v, "session/git.h", "new")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("the session file is still there")
	}
	want(t, v, "session/git.h", "new")

	// An old vcs signs in again. A sign-out removes that file too.
	write(t, path, old)
	if err := v.Delete("session/git.h"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := v.Get("session/git.h"); ok || err != nil {
		t.Errorf("the session is still there: %v %v", ok, err)
	}
}

func TestAnEmptyOldFileStays(t *testing.T) {
	v := newVault(t, nil)
	path := filepath.Join(v.Dir, "tokens", "h")
	write(t, path, "\n")
	if _, ok, err := v.Get("token/h"); ok || err != nil {
		t.Errorf("%v %v", ok, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
}

// When the vault cannot take the old files, they stay, and still give their values.
func TestMigrationThatFailsKeepsTheFiles(t *testing.T) {
	v := newVault(t, nil)
	// A file where the key directory must be.
	write(t, v.KeyDir, "x")
	path := filepath.Join(v.Dir, "tokens", "h")
	write(t, path, "host-token\n")
	got, ok, err := v.Get("token/h")
	if got != "host-token" || !ok || err != nil {
		t.Errorf("%q %v %v", got, ok, err)
	}
	if err := v.Put("token/h", "other", true); err == nil {
		t.Error("put passed")
	}
	if err := v.Delete("token/h"); err == nil {
		t.Error("delete passed")
	}
	if _, err := os.Stat(path); err != nil {
		t.Error("the old file is gone")
	}
}

func TestAWrongOrMissingKeyChangesNothing(t *testing.T) {
	otherKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	for name, c := range map[string]struct {
		ring  *ring
		spoil func(v *Vault, r *ring)
		want  string
	}{
		"wrong key file":   {&ring{down: true}, func(v *Vault, _ *ring) { write(t, keyFiles(v)[0], otherKey) }, "does not open it"},
		"missing key file": {&ring{down: true}, func(v *Vault, _ *ring) { _ = os.Remove(keyFiles(v)[0]) }, "cannot read its key file"},
		"short key":        {&ring{down: true}, func(v *Vault, _ *ring) { write(t, keyFiles(v)[0], "c2hvcnQ=") }, "damaged"},
		"not base64":       {&ring{down: true}, func(v *Vault, _ *ring) { write(t, keyFiles(v)[0], "!!") }, "key is damaged"},
		"wrong entry": {&ring{}, func(_ *Vault, r *ring) {
			for k := range r.entries {
				r.entries[k] = otherKey
			}
		}, "does not open it"},
		"missing entry":  {&ring{}, func(_ *Vault, r *ring) { clear(r.entries) }, "which gave none"},
		"keyring down":   {&ring{}, func(_ *Vault, r *ring) { r.down = true }, "which gave none"},
		"no keyring":     {&ring{}, func(v *Vault, _ *ring) { v.Ring = nil }, "this build has none"},
		"damaged file":   {&ring{down: true}, func(v *Vault, _ *ring) { write(t, v.Path(), "junk") }, "damaged"},
		"newer format":   {&ring{down: true}, func(v *Vault, _ *ring) { edit(t, v, func(e *envelope) { e.Version = 2 }) }, "newer vcs"},
		"changed header": {&ring{}, func(v *Vault, r *ring) { edit(t, v, func(e *envelope) { e.Nonce = e.Nonce[:4] }) }, "damaged"},
		"path as id":     {&ring{down: true}, func(v *Vault, _ *ring) { edit(t, v, func(e *envelope) { e.ID = "../../x" }) }, "damaged"},
	} {
		v := newVault(t, c.ring)
		put(t, v, "token/h", "secret-value")
		c.spoil(v, c.ring)
		before, _ := os.ReadFile(v.Path())
		_, ok, err := v.Get("token/h")
		if ok || !errors.Is(err, ErrLocked) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: get %v %v", name, ok, err)
		}
		if _, err := v.Names(); !errors.Is(err, ErrLocked) {
			t.Errorf("%s: names %v", name, err)
		}
		if err := v.Put("token/h", "x", true); !errors.Is(err, ErrLocked) {
			t.Errorf("%s: put %v", name, err)
		}
		if err := v.Delete("token/h"); !errors.Is(err, ErrLocked) {
			t.Errorf("%s: delete %v", name, err)
		}
		// An old file does not move into a vault that does not open, and it stays.
		old := filepath.Join(v.Dir, "tokens", "h")
		write(t, old, "old-token\n")
		if got, _, err := v.Get("token/h"); got != "old-token" || err != nil {
			t.Errorf("%s: old file %q %v", name, got, err)
		}
		if after, _ := os.ReadFile(v.Path()); !bytes.Equal(before, after) {
			t.Errorf("%s: the vault changed", name)
		}
		if _, err := os.Stat(old); err != nil {
			t.Errorf("%s: the old file is gone", name)
		}
	}
}

func edit(t *testing.T, v *Vault, f func(*envelope)) {
	t.Helper()
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		t.Fatal(err)
	}
	var e envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	f(&e)
	raw, _ = json.Marshal(e)
	write(t, v.Path(), string(raw))
}

func TestPromote(t *testing.T) {
	r := &ring{down: true}
	v := newVault(t, r)
	for range 2 { // no vault, then no keyring
		if err := v.Promote(); err != nil {
			t.Fatal(err)
		}
		put(t, v, "token/h", "t")
	}
	if len(keyFiles(v)) != 1 {
		t.Fatalf("%v", keyFiles(v))
	}
	r.down = false
	for range 2 {
		if err := v.Promote(); err != nil {
			t.Fatal(err)
		}
	}
	if len(keyFiles(v)) != 0 || len(r.entries) != 1 || v.KeyPlace() != "the system keyring" {
		t.Errorf("%v %d %q", keyFiles(v), len(r.entries), v.KeyPlace())
	}
	want(t, v, "token/h", "t")
}

func TestWritersDoNotLoseEntries(t *testing.T) {
	v := newVault(t, nil)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			c := *v
			if err := c.Put("token/h"+strconv.Itoa(i), "t", true); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if names, err := v.Names(); err != nil || len(names) != 20 || len(keyFiles(v)) != 1 {
		t.Errorf("%d %v %v", len(names), err, keyFiles(v))
	}
}

func TestNoHomeDirectoryMakesNoKeyFile(t *testing.T) {
	v := &Vault{Dir: t.TempDir(), KeyDir: "keys"}
	if err := v.Put("token/h", "t", true); err == nil {
		t.Error("it wrote a key to a relative path")
	}
}

func TestDefaultKeyDir(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	home := t.TempDir()
	if got := DefaultKeyDir(get, home); got != filepath.Join(home, ".local", "share", "vcs", "keys") {
		t.Errorf("%q", got)
	}
	env["XDG_DATA_HOME"] = filepath.Join(home, "data")
	if got := DefaultKeyDir(get, home); got != filepath.Join(home, "data", "vcs", "keys") {
		t.Errorf("%q", got)
	}
}
