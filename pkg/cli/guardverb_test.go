package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestGuardVerb(t *testing.T) {
	var out bytes.Buffer
	env := Env{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }, Stdin: strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"gh pr list"}}`)}
	if code := Run(context.Background(), []string{"guard"}, env); code != ExitOK || !strings.HasPrefix(out.String(), `{"hookSpecificOutput":`) {
		t.Errorf("deny: %d %q", code, out.String())
	}
	out.Reset()
	env.Stdin = nil
	if code := Run(context.Background(), []string{"guard"}, env); code != ExitOK || out.String() != "" {
		t.Errorf("no input: %d %q", code, out.String())
	}
	if code := Run(context.Background(), []string{"guard", "x"}, env); code != ExitUsage {
		t.Errorf("argument: %d", code)
	}
}
