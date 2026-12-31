package vault

import (
	"crypto/hkdf"
	"crypto/sha256"
)

// Subkey derives the key of one store of vcs from the key of the vault, by its label. id names
// the vault key, so a store can tell that its key changed. With no vault it returns a nil key.
// It never makes a vault: a store must not put a key in the keyring as a side effect.
func (v *Vault) Subkey(label string) (key []byte, id string, err error) {
	s, err := v.open()
	if err != nil || s == nil {
		return nil, "", err
	}
	key, err = hkdf.Key(sha256.New, s.key, nil, label, 32)
	return key, s.id, err
}

// Values gives each secret that vcs keeps, from the vault and from the files of an earlier vcs.
// Only the redaction of a log may use it.
func (v *Vault) Values() ([]string, error) {
	var out []string
	for _, old := range v.legacy() {
		out = append(out, old.value)
	}
	s, err := v.open()
	if err != nil || s == nil {
		return out, err
	}
	for _, value := range s.entries {
		out = append(out, value)
	}
	return out, nil
}
