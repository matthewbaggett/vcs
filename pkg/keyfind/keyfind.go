// Package keyfind looks for logins that the machine already holds: the remember cookie of a
// browser, and a password in the keyring of the system. It reads a secret only from a call that
// names one, so that the caller can ask the user first. It runs the tools of the system, sqlite3
// and secret-tool or security, and it never writes.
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
	"net"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Finder looks in the home folder of one user.
type Finder struct {
	Home string
	OS   string // linux or darwin. Another one finds nothing
	// Run runs a command and returns what it prints.
	Run func(ctx context.Context, name string, args ...string) (string, error)
}

// Cookie is a remember cookie that a browser holds. Value reads and returns it.
type Cookie struct {
	Browser string
	Name    string
	Value   func(ctx context.Context) (string, error)
}

// hostName limits what goes into a query.
var hostName = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// bare is the host with no port, as a cookie holds it.
func bare(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

type browser struct {
	name, dir string
	// app names the key of a Chromium browser in the keyring. Empty means Firefox.
	app, service string
}

func (f Finder) browsers() []browser {
	switch f.OS {
	case "linux":
		return []browser{
			{name: "Firefox", dir: ".mozilla/firefox/*"},
			{name: "Chrome", dir: ".config/google-chrome/*", app: "chrome"},
			{name: "Chromium", dir: ".config/chromium/*", app: "chromium"},
			{name: "Brave", dir: ".config/BraveSoftware/Brave-Browser/*", app: "brave"},
		}
	case "darwin":
		const lib = "Library/Application Support/"
		return []browser{
			{name: "Firefox", dir: lib + "Firefox/Profiles/*"},
			{name: "Chrome", dir: lib + "Google/Chrome/*", app: "chrome", service: "Chrome Safe Storage"},
			{name: "Chromium", dir: lib + "Chromium/*", app: "chromium", service: "Chromium Safe Storage"},
			{name: "Brave", dir: lib + "BraveSoftware/Brave-Browser/*", app: "brave", service: "Brave Safe Storage"},
		}
	}
	return nil
}

func (f Finder) query(ctx context.Context, db, sql string) ([]string, error) {
	// immutable reads the file of a browser that runs and holds its lock.
	uri := "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(db) + "?immutable=1"
	out, err := f.Run(ctx, "sqlite3", "-readonly", "-separator", "\t", uri, sql)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == '\n' || r == '\r' }), nil
}

// Cookies lists the cookies of these names that a browser holds for the host. It reads no value.
// The error tells why a search of a browser with a cookie file did not work.
func (f Finder) Cookies(ctx context.Context, host string, names []string) ([]Cookie, error) {
	host = bare(host)
	if !hostName.MatchString(host) {
		return nil, nil
	}
	var found []Cookie
	var fault error
	in := "'" + strings.Join(names, "','") + "'"
	for _, b := range f.browsers() {
		file, table, column := "cookies.sqlite", "moz_cookies", "host"
		if b.app != "" {
			file, table, column = "Cookies", "cookies", "host_key"
		}
		dbs, _ := filepath.Glob(filepath.Join(f.Home, b.dir, file))
		for _, db := range dbs {
			where := " FROM " + table + " WHERE " + column + " = '" + host + "' AND name "
			rows, err := f.query(ctx, db, "SELECT name"+where+"IN ("+in+")")
			if err != nil {
				fault = err
				continue
			}
			for _, name := range rows {
				if !slices.Contains(names, name) {
					continue
				}
				found = append(found, Cookie{Browser: b.name, Name: name, Value: func(ctx context.Context) (string, error) {
					col := "value"
					if b.app != "" {
						col = "hex(encrypted_value)"
					}
					rows, err := f.query(ctx, db, "SELECT "+col+where+"= '"+name+"'")
					if err != nil || len(rows) == 0 {
						return "", errors.Join(errors.New("the browser gave no value"), err)
					}
					if b.app == "" {
						return rows[0], nil
					}
					return f.decrypt(ctx, b, host, rows[0])
				}})
			}
		}
	}
	return found, fault
}

// decrypt opens a cookie value of a Chromium browser.
func (f Finder) decrypt(ctx context.Context, b browser, host, text string) (string, error) {
	data, err := hex.DecodeString(text)
	if err != nil || len(data) < 3 {
		return "", errors.New("the browser gave a value that vcs cannot read")
	}
	version, data := string(data[:3]), data[3:]
	// Linux uses a fixed word when no keyring holds a key.
	word, rounds := "peanuts", 1
	switch {
	case f.OS == "darwin":
		rounds = 1003
		word, err = f.secret(ctx, "security", "find-generic-password", "-w", "-s", b.service)
	case version == "v11":
		word, err = f.secret(ctx, "secret-tool", "lookup", "application", b.app)
	}
	if err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha1.New, word, []byte("saltysalt"), rounds, 16)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return "", errors.New("the browser gave a value that vcs cannot read")
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, []byte(strings.Repeat(" ", aes.BlockSize))).CryptBlocks(plain, data)
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(plain) {
		return "", errors.New("the key of the browser did not open the value")
	}
	plain = plain[:len(plain)-pad]
	// A new browser puts a hash of the host before the value.
	sum := sha256.Sum256([]byte(host))
	plain = []byte(strings.TrimPrefix(string(plain), string(sum[:])))
	return string(plain), nil
}

func (f Finder) secret(ctx context.Context, name string, args ...string) (string, error) {
	out, err := f.Run(ctx, name, args...)
	out = strings.TrimRight(out, "\r\n")
	if err != nil || out == "" {
		return "", errors.Join(errors.New("the keyring gave nothing"), err)
	}
	return out, nil
}

// Password reads the password that the keyring holds for a user of a host.
func (f Finder) Password(ctx context.Context, host, user string) (string, error) {
	switch f.OS {
	case "linux":
		return f.secret(ctx, "secret-tool", "lookup", "server", bare(host), "user", user)
	case "darwin":
		return f.secret(ctx, "security", "find-internet-password", "-w", "-s", bare(host), "-a", user)
	}
	return "", errors.New("vcs cannot read the keyring of this system")
}
