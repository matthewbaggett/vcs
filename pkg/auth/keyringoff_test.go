package auth

import (
	"errors"
	"testing"
)

// No test reaches the keyring of the person who runs it.
func TestTheKeyringIsOffInATest(t *testing.T) {
	t.Setenv("VCS_KEYRING_TEST", "")
	k := OSKeyring{}
	if err := k.Set("vcs", "vcs-test", "x"); !errors.Is(err, ErrKeyringOff) {
		t.Errorf("set: %v", err)
	}
	if _, err := k.Get("vcs", "vcs-test"); !errors.Is(err, ErrKeyringOff) {
		t.Errorf("get: %v", err)
	}
	if err := k.Delete("vcs", "vcs-test"); !errors.Is(err, ErrKeyringOff) {
		t.Errorf("delete: %v", err)
	}
	// VCS_NO_KEYRING wins, so that a built binary of a test stays off too.
	t.Setenv("VCS_KEYRING_TEST", "1")
	t.Setenv("VCS_NO_KEYRING", "1")
	if err := k.Set("vcs", "vcs-test", "x"); !errors.Is(err, ErrKeyringOff) {
		t.Errorf("set with VCS_NO_KEYRING: %v", err)
	}
}
