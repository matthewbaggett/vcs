package forge

import (
	"strings"
	"testing"
)

func TestReadBodyLimit(t *testing.T) {
	old := maxBody
	t.Cleanup(func() { maxBody = old })
	maxBody = 4

	if b, err := ReadBody(strings.NewReader("four")); err != nil || string(b) != "four" {
		t.Errorf("at the limit: %q %v", b, err)
	}
	if b, err := ReadBody(strings.NewReader("fiver")); err == nil || b != nil {
		t.Errorf("over the limit: %q %v", b, err)
	}
}
