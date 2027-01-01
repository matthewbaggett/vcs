// Package vault keeps every secret of vcs, each token and each web session, in one encrypted
// file. No password and no prompt opens it: its key is in the system keyring, or,
// when no keyring answers, in a key file outside the config directory.
//
// What this protects. With the key in a file, a copy of the config directory alone stays
// secret, such as a backup, a synced folder, or a committed dotfile. A program that runs as
// the same user can read both files, and so each secret. A key in the system keyring also
// keeps a copy of the whole home directory secret, as far as the keyring does. A program of the
// same user can still ask an open keyring for the key.
//
// A password can be a third place of the key later: the file names the place of its key.
//
// The files of an earlier vcs, tokens/<key> and session.<host>.json, are readable text until a
// sign-in or a sign-out moves them. Nothing here protects them before that.
package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Ring is the system keyring.
type Ring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

// Where the key of a vault is, as the vault file records it.
const (
	inKeyring = "keyring"
	inFile    = "file"
)

const (
	// service is the name of each entry of vcs in the keyring.
	service = "vcs"
	// keyUser starts the keyring user of a vault key. A space keeps it apart from a token key.
	keyUser = "vault key "
	version = 1
	// FileName is the name of the vault inside the config directory.
	FileName = "secrets.vault"
)

var (
	// ErrLocked means that a vault exists and its key does not open it.
	ErrLocked = errors.New("vcs cannot open its vault")
	// ErrNoKeyring means that the key would go to a file, and the caller wanted the keyring only.
	ErrNoKeyring = errors.New("no system keyring answered")
)

var idRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Vault is the store of one config directory.
type Vault struct {
	// Dir is the config directory. It holds the vault file.
	Dir string
	// KeyDir holds a key file, when no keyring takes the key.
	KeyDir string
	// Ring is the system keyring. A nil value leaves only the key file.
	Ring Ring
}

// DefaultKeyDir is where a key file goes: the data directory of the user, so that a copy of
// the config directory does not take the key along.
func DefaultKeyDir(getenv func(string) string, home string) string {
	base := getenv("XDG_DATA_HOME")
	if base == "" && runtime.GOOS == "windows" {
		base = getenv("LOCALAPPDATA")
	}
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "vcs", "keys")
}

// TokenEntry is the name of the entry that holds the token of a key.
func TokenEntry(key string) string { return "token/" + key }

// SessionEntry is the name of the entry that holds the web session of a host. A server name
// has no case, so the entry uses lower case.
func SessionEntry(host string) string { return "session/" + strings.ToLower(host) }

// Path is where the vault is.
func (v *Vault) Path() string { return filepath.Join(v.Dir, FileName) }

// envelope is the content of the vault file. Only Data is secret.
type envelope struct {
	Version int    `json:"version"`
	Key     string `json:"key"`
	ID      string `json:"id"`
	Nonce   []byte `json:"nonce"`
	Data    []byte `json:"data"`
}

func (e envelope) additional() []byte {
	return fmt.Appendf(nil, "vcs-vault|%d|%s|%s", e.Version, e.Key, e.ID)
}

// state is an open vault.
type state struct {
	place, id string
	key       []byte
	entries   map[string]string
}

func (v *Vault) keyFile(id string) string { return filepath.Join(v.KeyDir, id+".key") }

func (v *Vault) locked(format string, a ...any) error {
	return fmt.Errorf("%w %s: %w. vcs left it as it is. Unlock or restore the key, or delete that file and sign in again",
		ErrLocked, v.Path(), fmt.Errorf(format, a...))
}

// open reads the vault. It returns nil and no error when there is no vault. A writer can
// replace the key between the two reads, so a failure gets a second try.
func (v *Vault) open() (s *state, err error) {
	for range 2 {
		if s, err = v.openOnce(); err == nil {
			break
		}
	}
	return s, err
}

func (v *Vault) openOnce() (*state, error) {
	raw, err := os.ReadFile(v.Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var e envelope
	if json.Unmarshal(raw, &e) != nil || !idRe.MatchString(e.ID) {
		return nil, v.locked("the file is damaged")
	}
	if e.Version != version || (e.Key != inKeyring && e.Key != inFile) {
		// The file is good for the newer vcs, so the text does not offer to delete it.
		return nil, fmt.Errorf("%w %s: a newer vcs wrote it. Run vcs update. vcs left it as it is", ErrLocked, v.Path())
	}
	var encoded string
	if e.Key == inKeyring {
		if v.Ring == nil {
			return nil, v.locked("its key is in the system keyring, and this build has none")
		}
		if encoded, err = v.Ring.Get(service, keyUser+e.ID); err != nil {
			return nil, v.locked("its key is in the system keyring, which gave none: %w", err)
		}
	} else {
		data, err := os.ReadFile(v.keyFile(e.ID))
		if err != nil {
			return nil, v.locked("cannot read its key file: %w", err)
		}
		encoded = string(data)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, v.locked("the key is damaged")
	}
	aead, err := newAEAD(key)
	if err != nil || len(e.Nonce) != aead.NonceSize() {
		return nil, v.locked("the key or the file is damaged")
	}
	plain, err := aead.Open(nil, e.Nonce, e.Data, e.additional())
	if err != nil {
		return nil, v.locked("the key does not open it")
	}
	s := &state{place: e.Key, id: e.ID, key: key, entries: map[string]string{}}
	if json.Unmarshal(plain, &s.entries) != nil {
		return nil, v.locked("the file is damaged")
	}
	return s, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("wrong key length")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// write seals the entries and puts them in place of the old file in one step.
func (v *Vault) write(s *state) error {
	aead, err := newAEAD(s.key)
	if err != nil {
		return err
	}
	e := envelope{Version: version, Key: s.place, ID: s.id, Nonce: make([]byte, aead.NonceSize())}
	if _, err := rand.Read(e.Nonce); err != nil {
		return err
	}
	plain, err := json.Marshal(s.entries)
	if err != nil {
		return err
	}
	e.Data = aead.Seal(nil, e.Nonce, plain, e.additional())
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	// CreateTemp makes a file that only the owner can read.
	f, err := os.CreateTemp(v.Dir, FileName+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(append(raw, '\n'))
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), v.Path()); err != nil {
		return err
	}
	// A move of old files deletes them next, so the new name must be on the disk first.
	syncDir(v.Dir)
	return nil
}

// newState makes a key for a new vault and stores it in the keyring. With no keyring, and
// with fileKey true, the key goes to a key file.
func (v *Vault) newState(fileKey bool) (*state, error) {
	raw := make([]byte, 16+32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	s := &state{place: inKeyring, id: hex.EncodeToString(raw[:16]), key: raw[16:], entries: map[string]string{}}
	encoded := base64.StdEncoding.EncodeToString(s.key)
	cause := errors.New("this build has none")
	if v.Ring != nil {
		if cause = v.Ring.Set(service, keyUser+s.id, encoded); cause == nil {
			// A keyring that takes a key and does not give it back would lose every secret.
			got, err := v.Ring.Get(service, keyUser+s.id)
			if err == nil && got == encoded {
				return s, nil
			}
			cause = errors.Join(errors.New("it did not give the key back"), err)
			_ = v.Ring.Delete(service, keyUser+s.id)
		}
	}
	if !fileKey {
		return nil, fmt.Errorf("%w: %w", ErrNoKeyring, cause)
	}
	s.place = inFile
	// A relative path would put the key in the current directory, such as a checkout.
	if !filepath.IsAbs(v.KeyDir) {
		return nil, fmt.Errorf("vcs has no home directory for the key file: %q", v.KeyDir)
	}
	if err := os.MkdirAll(v.KeyDir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(v.keyFile(s.id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(encoded + "\n")
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return nil, err
	}
	return s, nil
}

func (v *Vault) dropKey(s *state) {
	if s.place == inFile {
		_ = os.Remove(v.keyFile(s.id))
	} else if v.Ring != nil {
		_ = v.Ring.Delete(service, keyUser+s.id)
	}
}

// Lock waits for the sole lock on the file. Closing the file releases it. Other stores of the
// config directory use it too.
func Lock(f *os.File) error { return lock(f) }

// commit writes the state and reads it back. It returns nil only when the file on the disk
// holds each entry.
func (v *Vault) commit(s *state) error {
	if err := v.write(s); err != nil {
		return err
	}
	back, err := v.open()
	if err != nil {
		return err
	}
	if back == nil || len(back.entries) != len(s.entries) {
		return fmt.Errorf("%s did not read back", v.Path())
	}
	for name, value := range s.entries {
		if back.entries[name] != value {
			return fmt.Errorf("%s did not read back", v.Path())
		}
	}
	return nil
}

// withLock runs f while no other vcs writes this vault.
func (v *Vault) withLock(f func() error) error {
	if err := os.MkdirAll(v.Dir, 0o700); err != nil {
		return err
	}
	lf, err := os.OpenFile(v.Path()+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lf.Close() }()
	if err := lock(lf); err != nil {
		return fmt.Errorf("cannot lock %s: %w", lf.Name(), err)
	}
	return f()
}

// Get reads one entry. An old file wins over an entry, because an earlier vcs wrote it since
// the last move. A read moves nothing: an earlier vcs on the same machine reads only the old
// files. Put and Delete move them.
func (v *Vault) Get(name string) (string, bool, error) {
	if old, ok := v.legacy()[name]; ok {
		return old.value, true, nil
	}
	s, err := v.open()
	if err != nil || s == nil {
		return "", false, err
	}
	value, ok := s.entries[name]
	return value, ok, nil
}

// Names lists the entries of the vault, in order. It never holds a value. LegacyFiles lists
// what is still outside the vault.
func (v *Vault) Names() ([]string, error) {
	s, err := v.open()
	if err != nil || s == nil {
		return nil, err
	}
	names := make([]string, 0, len(s.entries))
	for n := range s.entries {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, nil
}

// KeyPlace says where the key of the vault is: "the system keyring", or the path of the key
// file. It is empty when there is no vault.
func (v *Vault) KeyPlace() string {
	raw, err := os.ReadFile(v.Path())
	var e envelope
	if err != nil || json.Unmarshal(raw, &e) != nil || !idRe.MatchString(e.ID) {
		return ""
	}
	if e.Key == inFile {
		return v.keyFile(e.ID)
	}
	return "the system keyring"
}

// Put sets one entry, and makes the vault when there is none. With fileKey false, it writes
// only when the key is in the system keyring, and returns ErrNoKeyring otherwise.
func (v *Vault) Put(name, value string, fileKey bool) error {
	if err := v.migrate(name); err != nil {
		return err
	}
	return v.withLock(func() error {
		s, err := v.open()
		if err != nil {
			return err
		}
		fresh := s == nil
		if fresh {
			if s, err = v.newState(fileKey); err != nil {
				return err
			}
		} else if s.place == inFile && !fileKey {
			return fmt.Errorf("%w: the key of the vault is in a file", ErrNoKeyring)
		}
		s.entries[name] = value
		err = v.commit(s)
		if err != nil && fresh {
			_ = os.Remove(v.Path())
			v.dropKey(s)
		}
		return err
	})
}

// Delete removes one entry. A missing entry is not an error. A vault with no entry left goes
// away, with its key.
func (v *Vault) Delete(name string) error {
	if err := v.migrate(name); err != nil {
		return err
	}
	if _, err := os.Stat(v.Path()); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return v.withLock(func() error {
		s, err := v.open()
		if err != nil || s == nil {
			return err
		}
		if _, ok := s.entries[name]; !ok {
			return nil
		}
		delete(s.entries, name)
		if len(s.entries) > 0 {
			return v.commit(s)
		}
		if err := os.Remove(v.Path()); err != nil {
			return err
		}
		v.dropKey(s)
		return nil
	})
}

// Promote moves the key of a vault from its key file to the system keyring, when one answers.
// With no vault, or with the key in the keyring already, it does nothing.
func (v *Vault) Promote() error {
	if v.Ring == nil || v.KeyPlace() == "" || v.KeyPlace() == "the system keyring" {
		return nil
	}
	return v.withLock(func() error {
		old, err := v.open()
		if err != nil || old == nil || old.place != inFile {
			return err
		}
		next, err := v.newState(false)
		if errors.Is(err, ErrNoKeyring) {
			return nil
		}
		if err != nil {
			return err
		}
		next.entries = old.entries
		if err := v.commit(next); err != nil {
			// Put the old vault back, so that its key file still opens it.
			if back := v.write(old); back == nil {
				v.dropKey(next)
			}
			return err
		}
		v.dropKey(old)
		return nil
	})
}

// oldSecret is one file that an earlier vcs wrote, and its content.
type oldSecret struct {
	path, value string
}

// legacy reads the files that an earlier vcs kept, by entry name: tokens/<key> and
// session.<host>.json. A file that is empty or that vcs cannot read stays out.
func (v *Vault) legacy() map[string]oldSecret {
	out := map[string]oldSecret{}
	add := func(name, path string) {
		data, err := os.ReadFile(path)
		if value := string(bytes.TrimSpace(data)); err == nil && value != "" {
			out[name] = oldSecret{path, value}
		}
	}
	tokens, _ := filepath.Glob(filepath.Join(v.Dir, "tokens", "*"))
	for _, p := range tokens {
		if key, err := url.QueryUnescape(filepath.Base(p)); err == nil {
			add(TokenEntry(key), p)
		}
	}
	sessions, _ := filepath.Glob(filepath.Join(v.Dir, "session.*.json"))
	for _, p := range sessions {
		host := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), "session."), ".json")
		add(SessionEntry(host), p)
	}
	return out
}

// OldFile is the path of the old file that holds an entry, or "".
func (v *Vault) OldFile(name string) string { return v.legacy()[name].path }

// LegacyFiles lists the readable secret files that are still there.
func (v *Vault) LegacyFiles() []string {
	var out []string
	for _, f := range v.legacy() {
		out = append(out, f.path)
	}
	slices.Sort(out)
	return out
}

// movable reads the old files that a write of the entry name moves: each token file, and the
// session file of that entry only. An earlier vcs reads a session file and not the vault, and
// it has no other source of a session. So a token write must leave the session files alone.
func (v *Vault) movable(name string) map[string]oldSecret {
	out := v.legacy()
	maps.DeleteFunc(out, func(n string, _ oldSecret) bool {
		return n != name && strings.HasPrefix(n, SessionEntry(""))
	})
	return out
}

// migrate moves files of an earlier vcs into the vault, before a write of the entry name. Only
// a write calls it, such as a sign-in or a sign-out. It removes the files only after the vault
// reads back. A file wins over an entry. The key goes to a file when no keyring takes it: the
// secrets are readable text now.
func (v *Vault) migrate(name string) error {
	if len(v.movable(name)) == 0 {
		return nil
	}
	return v.withLock(func() error {
		old := v.movable(name)
		if len(old) == 0 {
			return nil
		}
		s, err := v.open()
		if err != nil {
			return err
		}
		fresh := s == nil
		if fresh {
			if s, err = v.newState(true); err != nil {
				return err
			}
		}
		for name, f := range old {
			s.entries[name] = f.value
		}
		if err := v.commit(s); err != nil {
			if fresh {
				_ = os.Remove(v.Path())
				v.dropKey(s)
			}
			return err
		}
		for _, f := range old {
			if err := os.Remove(f.path); err != nil {
				return err
			}
		}
		// This fails, as it should, when another file is still there.
		_ = os.Remove(filepath.Join(v.Dir, "tokens"))
		return nil
	})
}
