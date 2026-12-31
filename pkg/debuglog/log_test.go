package debuglog

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

func testVault(t *testing.T) (*vault.Vault, string) {
	t.Helper()
	dir := t.TempDir()
	v := &vault.Vault{Dir: dir, KeyDir: filepath.Join(dir, "keys")}
	if err := v.Put(vault.TokenEntry("h"), "vault-held-token-0001", true); err != nil {
		t.Fatal(err)
	}
	return v, dir
}

func logOf(t *testing.T, v *vault.Vault) *File {
	t.Helper()
	key, id, err := v.Subkey(KeyLabel)
	if err != nil || key == nil {
		t.Fatalf("key: %v", err)
	}
	return &File{Path: filepath.Join(v.Dir, FileName), Key: key, KeyID: id}
}

func lines(t *testing.T, f *File) ([]string, Info) {
	t.Helper()
	var out []string
	info, err := f.Read(func(line []byte) error {
		out = append(out, string(line))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out, info
}

func put(t *testing.T, f *File, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if err := f.Append([][]byte{[]byte(s + "\n")}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNoTokenReachesTheFile(t *testing.T) {
	const (
		header  = "header-token-aaaa1111"
		cookie  = "cookie-value-bbbb2222"
		setc    = "setcookie-value-cccc3333"
		created = "created-token-dddd4444"
		envTok  = "environment-token-eeee5555"
		pass    = "netrc-password-ffff6666"
		signed  = "signature-value-gggg7777"
		secret  = "the-secret-value-hhhh8888"
		form    = "form-password-iiii9999"
		ghp     = "ghp_0123456789abcdefghij0123456789ABCDEF"
		stored  = "vault-held-token-0001"
	)
	v, dir := testVault(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "secrets"):
			http.Error(w, "bad value "+secret, http.StatusInternalServerError)
		case strings.Contains(r.URL.Path, "page"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<input value="+form+">")
		default:
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Set-Cookie", "i_like="+setc+"; Path=/")
			w.Header().Set("Location", "https://files.example/a?X-Amz-Signature="+signed)
			_, _ = io.WriteString(w, `{"sha1":"`+created+`","data":[{"body":"echo `+header+` and `+ghp+`"}],"note":"`+stored+`"}`)
		}
	}))
	defer srv.Close()
	l := &Log{Dir: dir, Vault: v}
	l.Environ([]string{"SOME_TOKEN=" + envTok, "SSH_AUTH_SOCK=/run/agent", "MY_KEY=", "PATH=/usr/bin"})
	on := true
	l.Start(&on, "s1", "o/r", "main")
	client := &http.Client{Transport: l.Transport(http.DefaultTransport)}
	send := func(method, path, contentType, body string, set func(*http.Request)) {
		req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", contentType)
		if set != nil {
			set(req)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.ReadAll(res.Body)
		_ = res.Body.Close()
	}
	// The first record quotes a token that only a later request shows.
	l.Add("any", Record{Kind: Command, Args: []string{"comment", "add", "1", "--body", "it is " + header, "--token", "flag-value-jjjj0000", "https://me:" + pass + "@host/r.git", envTok, stored}})
	send("GET", "/api/v1/repos?token="+signed+"&page=2", "application/json", "", func(r *http.Request) {
		r.Header.Set("Authorization", "token "+header)
		r.Header.Set("Cookie", "i_like="+cookie)
	})
	send("PUT", "/api/v1/repos/o/r/actions/secrets/X", "application/json", `{"data":"`+secret+`"}`, func(r *http.Request) {
		r.SetBasicAuth("me", pass)
	})
	send("POST", "/user/page", "application/x-www-form-urlencoded", "password="+form, nil)
	send("POST", "/api/v1/repos/o/r/issues", "application/json", `{"title":"x","body":"cookie `+cookie+` Authorization: Bearer abcdefabcdefabcdefabcdef"}`, nil)
	l.Flush()

	got, _ := lines(t, logOf(t, v))
	all := strings.Join(got, "\n")
	for _, s := range []string{header, cookie, setc, created, envTok, pass, signed, secret, form, ghp, stored, "flag-value-jjjj0000", "abcdefabcdefabcdefabcdef", base64.StdEncoding.EncodeToString([]byte("me:" + pass))} {
		if strings.Contains(all, s) {
			t.Errorf("%q reached the log:\n%s", s, all)
		}
	}
	for _, want := range []string{`"kind":"command"`, `"kind":"request"`, `"kind":"fault"`, `page=2`, `\"title\":\"x\"`, `"session":"s1"`} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in the log:\n%s", want, all)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil || bytes.Contains(raw, []byte("comment")) {
		t.Errorf("the file is readable text: %v", err)
	}
}

func TestAFailedRequestIsAFaultWithNoToken(t *testing.T) {
	v, dir := testVault(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	l := &Log{Dir: dir, Vault: v}
	on := true
	l.Start(&on, "", "", "")
	res, err := (&http.Client{Transport: l.Transport(http.DefaultTransport)}).Get(srv.URL + "/a?access_token=query-token-kkkk1111&head_sha=abc123def456")
	if err == nil {
		_ = res.Body.Close()
		t.Fatal("no error")
	}
	l.Flush()
	got, _ := lines(t, logOf(t, v))
	all := strings.Join(got, "\n")
	if !strings.Contains(all, `"kind":"fault"`) || !strings.Contains(all, "head_sha=abc123def456") || strings.Contains(all, "query-token") {
		t.Fatal(all)
	}
}

func TestACutFileStillReads(t *testing.T) {
	v, dir := testVault(t)
	f := logOf(t, v)
	put(t, f, `"one"`, `"two"`)
	path := filepath.Join(dir, FileName)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, f, `"three"`)
	full, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Cut the last frame at each of its bytes.
	for n := len(whole) + 1; n < len(full); n++ {
		if err := os.WriteFile(path, full[:n], 0o600); err != nil {
			t.Fatal(err)
		}
		got, info := lines(t, f)
		if !slices.Equal(got, []string{`"one"`, `"two"`}) || !info.Cut {
			t.Fatalf("cut at %d: %v, %+v", n, got, info)
		}
		put(t, f, `"four"`)
		got, info = lines(t, f)
		if !slices.Equal(got, []string{`"one"`, `"two"`, `"four"`}) || info.Cut {
			t.Fatalf("after a write on a cut at %d: %v, %+v", n, got, info)
		}
	}
	// A crash in the first write leaves a part of the header.
	for _, n := range []int{0, 3, headerLen - 1} {
		if err := os.WriteFile(path, full[:n], 0o600); err != nil {
			t.Fatal(err)
		}
		if got, _ := lines(t, f); len(got) != 0 {
			t.Fatalf("header cut at %d: %v", n, got)
		}
		put(t, f, `"new"`)
		if got, _ := lines(t, f); !slices.Equal(got, []string{`"new"`}) {
			t.Fatalf("header cut at %d: %v", n, got)
		}
	}
}

func TestAMovedFrameFails(t *testing.T) {
	v, dir := testVault(t)
	f := logOf(t, v)
	path := filepath.Join(dir, FileName)
	put(t, f, `"one"`)
	one, _ := os.ReadFile(path)
	put(t, f, `"two"`)
	two, _ := os.ReadFile(path)
	a, b := one[headerLen:], two[len(one):]
	swapped := slices.Concat(two[:headerLen], b, a)
	if err := os.WriteFile(path, swapped, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Read(func([]byte) error { return nil }); !errors.Is(err, errDamaged) {
		t.Fatalf("swapped frames: %v", err)
	}
}

func TestTrimKeepsTheNewestAndPurgeKeepsByChoice(t *testing.T) {
	v, dir := testVault(t)
	f := logOf(t, v)
	f.Max = 600
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		put(t, f, `"`+s+`"`)
	}
	got, info := lines(t, f)
	if info.Size > 600 || len(got) == 0 || len(got) == 10 || got[len(got)-1] != `"j"` {
		t.Fatalf("trim: %v, %+v", got, info)
	}
	put(t, f, `"k"`)
	removed, err := f.Keep(func(line []byte) bool { return string(line) == `"k"` })
	if got, _ := lines(t, f); err != nil || removed == 0 || !slices.Equal(got, []string{`"k"`}) {
		t.Fatalf("keep: %d, %v, %v", removed, err, got)
	}
	put(t, f, `"l"`)
	if got, _ := lines(t, f); len(got) != 2 {
		t.Fatalf("append after keep: %v", got)
	}
	if err := f.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("remove: %v", err)
	}
}

func TestALogOfAnOlderKeyMovesAside(t *testing.T) {
	v, dir := testVault(t)
	f := logOf(t, v)
	put(t, f, `"old"`)
	other := *f
	other.KeyID = strings.Repeat("0", keyIDLen)
	if _, err := other.Read(func([]byte) error { return nil }); !errors.Is(err, ErrOtherKey) {
		t.Fatalf("read: %v", err)
	}
	put(t, &other, `"new"`)
	if got, _ := lines(t, &other); !slices.Equal(got, []string{`"new"`}) {
		t.Fatalf("new log: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName+".old")); err != nil {
		t.Fatal(err)
	}
}

func TestHostsAndFlag(t *testing.T) {
	v, dir := testVault(t)
	l := &Log{Dir: dir, Vault: v}
	l.Start(nil, "", "", "")
	if !l.Enabled("git.grey.ooo") || !l.Enabled("api.git.grey.ooo") || l.Enabled("github.com") {
		t.Fatal("default hosts")
	}
	for text, want := range map[string]bool{`debug_hosts = []`: false, `debug_hosts = ["github.com"]`: true, `other = 1`: false, `debug_hosts = [`: false} {
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		l.Start(nil, "", "", "")
		if l.Enabled("github.com") != want {
			t.Errorf("%s: github.com", text)
		}
	}
	off := false
	l.Start(&off, "", "", "")
	l.Add("git.grey.ooo", Record{Kind: Command})
	l.Flush()
	if _, err := os.Stat(filepath.Join(dir, FileName)); err == nil {
		t.Fatal("--debug=false wrote a log")
	}
	var none *Log
	none.Start(nil, "", "", "")
	none.Add("h", Record{})
	none.Secret("x")
	none.Flush()
	if none.Enabled("h") {
		t.Fatal("a nil log is on")
	}
}

func TestWithNoVaultNothingIsKeptAndNoVaultIsMade(t *testing.T) {
	dir := t.TempDir()
	var warn strings.Builder
	l := &Log{Dir: dir, Vault: &vault.Vault{Dir: dir, KeyDir: filepath.Join(dir, "keys")}, Warn: &warn, Now: time.Now}
	on := true
	l.Start(&on, "", "", "")
	l.Add("h", Record{Kind: Command})
	l.Flush()
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 0 || !strings.Contains(warn.String(), "vcs auth setup") {
		t.Fatalf("%v %v %q", left, err, warn.String())
	}
}

func TestALongAnswerKeepsNoBody(t *testing.T) {
	v, dir := testVault(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, strings.Repeat("x", bodyLimit+1))
	}))
	defer srv.Close()
	l := &Log{Dir: dir, Vault: v}
	on := true
	l.Start(&on, "", "", "")
	res, err := (&http.Client{Transport: l.Transport(http.DefaultTransport)}).Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	l.Flush()
	got, _ := lines(t, logOf(t, v))
	if len(body) != bodyLimit+1 || len(got) != 1 || strings.Contains(got[0], "xxxx") {
		t.Fatalf("%d %v", len(body), len(got))
	}
}
