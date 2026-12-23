package cli

import (
	"strings"
	"testing"
)

func TestPRWatchGivesTheSuccessTextForExitZeroOnly(t *testing.T) {
	v, ok := Find("pr", "watch")
	if !ok {
		t.Fatal("no pr watch")
	}
	for code, want := range map[int]string{
		ExitOK: v.Hints[OutOK], ExitFail: v.Hints[OutFail], ExitConflict: v.Hints[OutConflict],
		ExitClosed: v.Hints[OutClosed], ExitTimeout: v.Hints[OutTimeout], ExitBusy: v.Hints[OutBusy], 99: "",
	} {
		var out strings.Builder
		hint(v, code, opts{caller: "claude"}, Env{Stderr: &out, Getenv: func(string) string { return "" }})
		got := strings.TrimSpace(strings.TrimPrefix(out.String(), "vcs: next: "))
		if got != want || (code != ExitOK && got == v.Hints[OutOK]) {
			t.Errorf("exit %d: %q, want %q", code, got, want)
		}
	}
}
