package keyfind

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seal makes a cookie value as a Chromium browser does.
func seal(t *testing.T, version, word string, rounds int, plain string) string {
	t.Helper()
	key, err := pbkdf2.Key(sha1.New, word, []byte("saltysalt"), rounds, 16)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	data := []byte(plain + strings.Repeat(string(rune(pad)), pad))
	cipher.NewCBCEncrypter(block, []byte(strings.Repeat(" ", aes.BlockSize))).CryptBlocks(data, data)
	return strings.ToUpper(hex.EncodeToString(append([]byte(version), data...)))
}

// profile makes an empty cookie file, so that a search finds it.
func profile(t *testing.T, home, path string) {
	t.Helper()
	p := filepath.Join(home, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCookiesOfEachBrowser(t *testing.T) {
	sum := sha256.Sum256([]byte("git.example"))
	for _, tc := range []struct {
		os, path, browser, stored, key string
	}{
		{"linux", ".mozilla/firefox/a.default/cookies.sqlite", "Firefox", "plain", ""},
		{"linux", ".config/google-chrome/Default/Cookies", "Chrome", seal(t, "v10", "peanuts", 1, "plain"), ""},
		{"linux", ".config/chromium/Default/Cookies", "Chromium", seal(t, "v11", "k", 1, string(sum[:])+"plain"), "secret-tool lookup application chromium"},
		{"darwin", "Library/Application Support/Google/Chrome/Default/Cookies", "Chrome", seal(t, "v10", "k", 1003, "plain"), "security find-generic-password -w -s Chrome Safe Storage"},
	} {
		home := t.TempDir()
		profile(t, home, tc.path)
		var asked []string
		f := Finder{Home: home, OS: tc.os, Run: func(_ context.Context, name string, args ...string) (string, error) {
			line := name + " " + strings.Join(args, " ")
			asked = append(asked, line)
			switch {
			case name != "sqlite3" && line == tc.key:
				return "k\n", nil
			case name == "sqlite3" && strings.Contains(line, "SELECT name FROM"):
				return "persistent\n", nil
			case name == "sqlite3":
				return tc.stored + "\n", nil
			}
			return "", errors.New("unexpected")
		}}
		found, err := f.Cookies(context.Background(), "git.example:3000", []string{"persistent"})
		if err != nil || len(found) != 1 || found[0].Browser != tc.browser {
			t.Fatalf("%s: %v %v", tc.path, found, err)
		}
		if len(asked) != 1 {
			t.Errorf("%s: the search read more than the names: %q", tc.path, asked)
		}
		if v, err := found[0].Value(context.Background()); err != nil || v != "plain" {
			t.Errorf("%s: value %q %v", tc.path, v, err)
		}
	}
}

func TestCookiesThatCannotBeRead(t *testing.T) {
	home := t.TempDir()
	profile(t, home, ".config/google-chrome/Default/Cookies")
	stored := ""
	f := Finder{Home: home, OS: "linux", Run: func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.Contains(args[len(args)-1], "SELECT name FROM") {
			return "persistent\n", nil
		}
		return stored, nil
	}}
	found, err := f.Cookies(context.Background(), "git.example", []string{"persistent"})
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
	for _, v := range []string{"", "zz", hex.EncodeToString([]byte("v10short")), seal(t, "v10", "wrong", 1, "plain")} {
		stored = v
		if got, err := found[0].Value(context.Background()); err == nil && got == "plain" {
			t.Errorf("%q gave %q", v, got)
		}
	}
	f.Run = func(context.Context, string, ...string) (string, error) { return "", errors.New("no sqlite3") }
	if found, err := f.Cookies(context.Background(), "git.example", []string{"persistent"}); err == nil || len(found) != 0 {
		t.Error(found, err)
	}
	if found, err := f.Cookies(context.Background(), "a' OR '1", []string{"persistent"}); err != nil || found != nil {
		t.Error(found, err)
	}
}

func TestPassword(t *testing.T) {
	for _, tc := range []struct{ os, want string }{
		{"linux", "secret-tool lookup server git.example user me"},
		{"darwin", "security find-internet-password -w -s git.example -a me"},
		{"windows", ""},
	} {
		var asked string
		f := Finder{OS: tc.os, Run: func(_ context.Context, name string, args ...string) (string, error) {
			asked = name + " " + strings.Join(args, " ")
			return "pw\n", nil
		}}
		v, err := f.Password(context.Background(), "git.example", "me")
		if asked != tc.want || (tc.want != "" && v != "pw") || (tc.want == "" && err == nil) {
			t.Errorf("%s: %q %q %v", tc.os, asked, v, err)
		}
	}
}
