package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type mcpGot struct {
	ID     any `json:"id"`
	Result struct {
		ProtocolVersion string `json:"protocolVersion"`
		IsError         bool   `json:"isError"`
		Content         []struct {
			Text string `json:"text"`
		} `json:"content"`
		Tools []struct {
			Name        string          `json:"name"`
			Annotations map[string]bool `json:"annotations"`
		} `json:"tools"`
	} `json:"result"`
	Error *mcpError `json:"error"`
}

// mcpSession sends the lines to vcs mcp and reads each reply.
func mcpSession(t *testing.T, c forge.Client, lines ...string) []mcpGot {
	t.Helper()
	var out, errs bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &errs, Stdin: strings.NewReader(strings.Join(lines, "\n") + "\n"),
		Version: "v9", IsTerminal: true,
		Getenv:    func(string) string { return "" },
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
	}
	if code := Run(context.Background(), []string{"mcp"}, env); code != ExitOK {
		t.Fatalf("code %d: %s", code, errs.String())
	}
	var got []mcpGot
	dec := json.NewDecoder(&out)
	for dec.More() {
		var g mcpGot
		if err := dec.Decode(&g); err != nil {
			t.Fatal(err)
		}
		got = append(got, g)
	}
	return got
}

func toolCall(id, tool string, args ...string) string {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": map[string]any{"args": args}}})
	return string(b)
}

func TestMCPListsTheToolsAndRunsAReadAndAWrite(t *testing.T) {
	c := fake{pr: forge.PRStatus{State: "open", CI: "success", HeadSHA: "abc", URL: "u"}}
	got := mcpSession(t, c,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		toolCall("read", "pr_status", "12"),
		toolCall("write", "comment_add", "12", "--body", "The test is done."),
		toolCall("usage", "pr_status"),
	)
	if len(got) != 5 || got[0].Result.ProtocolVersion != "2025-03-26" {
		t.Fatalf("%+v", got)
	}
	read := map[string]bool{}
	for _, tool := range got[1].Result.Tools {
		read[tool.Name] = tool.Annotations["readOnlyHint"]
	}
	if !read["pr_status"] || !read["pr_feedback_list"] || read["comment_add"] || read["pr_merge"] {
		t.Errorf("marks: %v", read)
	}
	for _, no := range []string{"auth_setup", "session_login", "session_import", "secret_set", "pr_watch", "watcher_run", "mcp", "update", "guard"} {
		if _, ok := read[no]; ok {
			t.Errorf("%s is a tool", no)
		}
	}
	if r := got[2].Result; r.IsError || !strings.HasPrefix(r.Content[0].Text, "open\t") {
		t.Errorf("read: %+v", r)
	}
	if r := got[3].Result; r.IsError || !strings.Contains(r.Content[0].Text, "/c/901") {
		t.Errorf("write: %+v", r)
	}
	// The verb ran as an agent, so its hint is there, though the session has a terminal.
	if r := got[4].Result; !r.IsError || !strings.Contains(r.Content[0].Text, "exit 64") || !strings.Contains(r.Content[0].Text, "vcs: next:") {
		t.Errorf("usage: %+v", r)
	}
}

func TestMCPRefusals(t *testing.T) {
	got := mcpSession(t, fake{},
		`not json`,
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		toolCall("3", "auth_setup"),
		toolCall("4", "subscribe", "wait"),
		toolCall("5", "pr_events", "12", "--follow"),
	)
	if len(got) != 6 || got[0].Error.Code != -32700 || got[1].Error.Code != -32601 || got[2].Error != nil || got[3].Error.Code != -32602 {
		t.Fatalf("%+v", got)
	}
	for _, g := range got[4:] {
		if !g.Result.IsError {
			t.Errorf("%+v", g)
		}
	}
}

// A name in a list of the server that no verb has is a typing error, and could leave a verb open.
func TestMCPListsNameRealVerbs(t *testing.T) {
	var words []string
	for _, v := range Tree {
		words = append(words, strings.TrimSpace(v.Noun+" "+v.Name))
	}
	for _, w := range append(append([]string{}, mcpReads...), mcpNoVerb...) {
		if !slices.Contains(words, w) {
			t.Errorf("no verb %q", w)
		}
	}
}
