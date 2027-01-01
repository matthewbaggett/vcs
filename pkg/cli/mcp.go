package cli

// vcs mcp is a Model Context Protocol (MCP) server on standard input and output, with one tool
// for each verb. It runs the verb itself, with the same checks and lint as a shell call.
// docs/Plans/watcher.md, "The agent tool server", gives the rules.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

func init() {
	NounPurpose["mcp"] = "Offer the verbs to an agent app as tools."
	Tree = append(Tree, Verb{
		Noun: "mcp", Name: "",
		Usage:   "vcs mcp",
		Summary: "Run a Model Context Protocol server on standard input and output. An agent app starts it in the folder of the project. Each verb is one tool, with a mark that says whether it only reads, so the app can ask a person before a write. A tool takes the arguments of the verb as a list, and runs the verb as an agent, with the same checks and lint. No network port opens. No tool signs in or takes a password, a token, or a secret. A deny rule of an agent app for shell commands does not cover these tools, so add a rule for each tool that the agent must not use. A verb that waits, such as vcs pr watch, is not a tool.",
		Output:  "One message of the protocol on each line.",
		Exits:   []string{"0 the input ended", "1 the input or the output broke", "64 usage error"},
		Hints:   map[string]string{OutOK: "", OutFail: "", OutUsage: "run vcs mcp with no argument", OutUnavailable: ""},
	})
}

// mcpVersions are the protocol versions that this server speaks, with the newest first.
var mcpVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// mcpNoNoun are the nouns with no tool: they sign in, change vcs itself, build its own pages,
// pass another program through, or serve a harness.
var mcpNoNoun = []string{"mcp", "auth", "update", "docs", "site", "guard", "lexi", "alex", "vale"}

// mcpNoVerb are the other verbs with no tool: a sign-in, a secret value, a program of the
// repository, and each verb that waits.
var mcpNoVerb = []string{
	"session login", "session import", "session logout", "secret set", "hooks run",
	"watcher run", "pr watch", "ci watch", "subscribe wait",
}

// mcpReads are the last words of the verbs that only read. Each other verb counts as a write, so
// a new verb is a write until someone adds it here.
var mcpReads = []string{
	"pr status", "pr statuses", "pr list", "pr deps", "pr waiting", "issue timeline", "issue list", "issue newer", "issue top",
	"issue view", "ci failed", "ci runs", "ci jobs", "ci graph", "ci artifacts", "ci log",
	"comment list", "milestone list", "milestone view", "label list", "board list", "board view",
	"time list", "time total", "protection list", "runners list", "secret list", "stopwatch list",
	"stopwatch records", "package list", "release list", "release view", "pr feedback list",
	"subscribe list", "session status", "watcher status", "debug stats", "hooks detect",
	"hooks check", "check screenshots", "check attribution", "lint files", "lint staged",
	"lint text", "lint rules", "lint why", "doctor", "version", "help",
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
	words       string
}

// mcpTools lists one tool for each verb that an agent app can call.
func mcpTools() []mcpTool {
	var out []mcpTool
	for _, v := range listed() {
		words := strings.TrimSpace(v.Noun + " " + v.Name)
		if slices.Contains(mcpNoNoun, v.Noun) || slices.Contains(mcpNoVerb, words) {
			continue
		}
		read := slices.Contains(mcpReads, words)
		out = append(out, mcpTool{
			Name:        strings.ReplaceAll(words, " ", "_"),
			Description: v.Summary + "\nUsage: " + v.Usage,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{"args": map[string]any{
					"type": "array", "items": map[string]any{"type": "string"},
					"description": "Each argument and flag after `vcs " + words + "`, one in each item.",
				}},
			},
			Annotations: map[string]any{"readOnlyHint": read},
			words:       words,
		})
	}
	return out
}

// mcpRefusal says why the arguments of a tool are not allowed, or "". An argument must not turn
// a tool into another verb, or make it wait.
func mcpRefusal(words string, args []string) string {
	for _, a := range args {
		if a == "--follow" || strings.HasPrefix(a, "--follow=") {
			return "--follow waits without an end, so it is not a tool"
		}
		if _, ok := Find(words, a); ok {
			return "use the tool of that verb: " + words + " " + a
		}
	}
	return ""
}

type mcpRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ProtocolVersion string `json:"protocolVersion"`
		Name            string `json:"name"`
		Arguments       struct {
			Args []string `json:"args"`
		} `json:"arguments"`
	} `json:"params"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpReply struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

// maxMCPLine is the longest request, such as a comment with a long body.
const maxMCPLine = 4 << 20

func mcpVerb(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) != 0 {
		return usage(env, v)
	}
	if env.Stdin == nil {
		return ExitFail
	}
	// A program that a verb starts, such as git, must not read the requests, and must not ask a
	// person for a password.
	if env.Stdin == io.Reader(os.Stdin) {
		null, err := os.Open(os.DevNull)
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		defer func(stdin *os.File) { os.Stdin = stdin; _ = null.Close() }(os.Stdin)
		os.Stdin = null
		_ = os.Setenv("GIT_TERMINAL_PROMPT", "0")
	}
	in := bufio.NewScanner(env.Stdin)
	in.Buffer(nil, maxMCPLine)
	out := json.NewEncoder(env.Stdout)
	for in.Scan() {
		line := bytes.TrimSpace(in.Bytes())
		if len(line) == 0 {
			continue
		}
		var req mcpRequest
		reply := mcpReply{Version: "2.0", ID: json.RawMessage("null")}
		if err := json.Unmarshal(line, &req); err != nil {
			reply.Error = &mcpError{-32700, "the line is not a request"}
		} else {
			// A notification has no id, and gets no reply.
			if len(req.ID) == 0 {
				continue
			}
			reply.ID = req.ID
			reply.Result, reply.Error = mcpAnswer(ctx, req, env)
		}
		if err := out.Encode(reply); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
	}
	if err := in.Err(); err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	return ExitOK
}

func mcpAnswer(ctx context.Context, req mcpRequest, env Env) (any, *mcpError) {
	switch req.Method {
	case "initialize":
		version := mcpVersions[0]
		if slices.Contains(mcpVersions, req.Params.ProtocolVersion) {
			version = req.Params.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "vcs", "version": env.Version},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpTools()}, nil
	case "tools/call":
		tools := mcpTools()
		i := slices.IndexFunc(tools, func(t mcpTool) bool { return t.Name == req.Params.Name })
		if i < 0 {
			return nil, &mcpError{-32602, "no such tool: " + req.Params.Name}
		}
		words, args := tools[i].words, req.Params.Arguments.Args
		if why := mcpRefusal(words, args); why != "" {
			return mcpText(why, true), nil
		}
		text, code := mcpRun(ctx, append(strings.Fields(words), args...), env)
		if code != ExitOK {
			text += "exit " + strconv.Itoa(code) + "\n"
		}
		return mcpText(text, code != ExitOK), nil
	}
	return nil, &mcpError{-32601, "no such method: " + req.Method}
}

func mcpText(text string, failed bool) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": failed}
}

// mcpRun runs one command line for a tool, as an agent with no terminal and no input. It gives
// the output and then the messages.
func mcpRun(ctx context.Context, args []string, env Env) (string, int) {
	var out, errs bytes.Buffer
	env.Stdout, env.Stderr, env.Stdin = &out, &errs, strings.NewReader("")
	env.IsTerminal, env.ReadPassword, env.Width = false, nil, nil
	code := Run(ctx, args, env)
	return out.String() + errs.String(), code
}
