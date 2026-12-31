package cli

import (
	"strings"
	"testing"
)

// Each verb that sends a comment or a review refuses an AI credit line, with no prose checker.
func TestCommentAndReviewRefuseACreditLine(t *testing.T) {
	body := "Looks good.\n\n" + creditLine
	for _, args := range [][]string{
		{"comment", "add", "12", "--body", body},
		{"comment", "edit", "12", "--body", body},
		{"comment", "reply", "12", "--body", body},
		{"pr", "review", "12", "--event", "approve", "--body", body},
		{"pr", "review", "12", "--body", "Fine.", "--path", "a.go", "--line", "1", "--inline-body", body},
	} {
		code, _, errs := run(t, fake{}, nil, false, args...)
		if code != ExitLint || !strings.Contains(errs, "AI credit line") {
			t.Errorf("%q: %d %q", args[:2], code, errs)
		}
	}
}
