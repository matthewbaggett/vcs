// Package cli runs the vcs verbs. It holds no global state, so a test can drive it.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/debuglog"
	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/guard"
	"git.grey.ooo/packages/vcs/pkg/lint"
	"git.grey.ooo/packages/vcs/pkg/session"
	"git.grey.ooo/packages/vcs/pkg/update"
	"git.grey.ooo/packages/vcs/pkg/vault"
	"git.grey.ooo/packages/vcs/pkg/watcher"
)

// Env is everything the verbs take from outside the process.
type Env struct {
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	// ConfigDir holds the settings and the vault.
	ConfigDir string
	// Vault holds the tokens and the web sessions. A nil value takes a vault in ConfigDir with
	// its key file there too, which only a test wants.
	Vault *vault.Vault
	// BaseURL returns the web address of a host, such as https://git.grey.ooo.
	BaseURL func(host string) string
	Getenv  func(string) string
	// IsTerminal tells whether stdin and stdout are both terminals.
	IsTerminal bool
	// Width gives the columns of the terminal. A nil value or 0 means unknown.
	Width func() int
	// ReadPassword reads a password from the terminal without an echo. A nil value turns the
	// login prompt off.
	ReadPassword func() (string, error)
	// KnownUser returns the user name that an existing tea or fj login holds for a host, or "".
	KnownUser func(host string) string
	// RemoteURL returns the URL of the home remote.
	RemoteURL func() (string, error)
	// NewClient builds a driver for a host and a repo. It returns forge.ErrUnsupported
	// when the host has no driver.
	NewClient func(host, repo string) (forge.Client, error)
	// TokenClient builds a driver from what a client of the watcher sends: the kind of forge, its
	// address, the repo, and the token. It reads no file and no vault.
	TokenClient func(kind, base, repo, token string) (forge.Client, error)
	// FollowPR asks the watcher for one pull request. It starts a watcher when none runs, and
	// calls each with every answer until ctx ends. A nil value means no watcher.
	FollowPR func(ctx context.Context, host, repo string, pr, interval int, each func(watcher.Message) bool) error
	// NotifyClient builds a Forgejo driver for a server address and a token of a CI runner.
	NotifyClient func(server, repo, token string) forge.Client
	// QuietClient is NewClient for a call that must print nothing. Nil means NewClient.
	QuietClient func(host, repo string) (forge.Client, error)
	// WatchDir holds the commits that a push sent. Empty turns the notice of a red run off.
	WatchDir string
	// Sleep waits between two polls. A nil value waits in real time.
	Sleep func(ctx context.Context, d time.Duration)
	// Now and Hostname feed the trace stamp. A nil value reads the clock and the host.
	Now      func() time.Time
	Hostname func() string
	// Auth holds what the auth verbs need. A nil value turns them off.
	Auth *AuthEnv
	// Checkers lint each text that a write verb sends. A finding stops the send.
	Checkers []lint.Checker
	// Advisory tells whether a finding is advisory. An advisory finding prints, but it doesn't
	// stop a send. A nil value makes every finding a stop.
	Advisory func(lint.Finding) bool
	// NewVale builds a Vale checker from a .vale.ini path. `vcs git commit` uses it to lint the
	// staged Markdown. A nil value turns that step off.
	NewVale func(config string) (*lint.Vale, error)
	// Exec runs a program with the given streams and returns its exit code. The git verbs use it.
	Exec func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int
	// Self is the path of this binary. `vcs docs report` runs it on a scenario.
	Self string
	// Version is the release tag, or dev-<sha> for a dev build. `vcs version` prints it.
	Version string
	// Pid and PidAlive feed the pid file of pr watch. A nil value reads the real process table.
	Pid      func() int
	PidAlive func(pid int) bool
	// Update is this binary as the update verb sees it. A nil value turns the verb off.
	Update *update.Updater
	// Debug is the debug log. A nil value records nothing.
	Debug *debuglog.Log
	// next holds the next line that a verb chose for this run. See setNext.
	next *string
	// columns names the fields of each row, when the caller asked for JSON.
	columns []string
}

// setNext replaces the next line of a failed run with one that names the exact fix.
func (e Env) setNext(line string) {
	if e.next != nil {
		*e.next = line
	}
}

// IsAgent tells whether an agent called vcs.
func (e Env) IsAgent(flag string) bool {
	switch flag {
	case "agent":
		return true
	case "human":
		return false
	}
	switch e.Getenv("VCS_CALLER") {
	case "agent":
		return true
	case "human":
		return false
	}
	return e.AgentSession()
}

// AgentSession tells whether the process runs in the session of an agent. It reads no flag and no
// VCS_CALLER, so a caller cannot say that it is a person.
func (e Env) AgentSession() bool {
	// Claude Code sets the first two, and OpenCode the rest. Other agent tools set AI_AGENT.
	if e.Getenv("CLAUDECODE") == "1" || e.Getenv("CLAUDE_CODE_ENTRYPOINT") != "" ||
		e.Getenv("OPENCODE") == "1" || e.Getenv("AGENT") == "1" || e.Getenv("AI_AGENT") != "" {
		return true
	}
	return !e.IsTerminal
}

type opts struct {
	pos    []string
	flags  map[string]string
	repo   string
	host   string
	caller string
	inputs []string // each --input value, in order
	// atHost and atRepo are the repo that the command works on. A flag or the remote names it.
	atHost, atRepo string
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// runLine runs one command line and returns the exit code.
func runLine(ctx context.Context, args []string, env Env) int {
	args = expandAlias(args)
	// A help flag wins over everything, so nothing goes to git or to the forge.
	if words, ok := helpRequest(args); ok {
		return help(words, env)
	}
	tellRed(ctx, env, args)
	if len(args) >= 2 && args[0] == "git" {
		// The git verbs pass their arguments to git. The flag parser would refuse most of them.
		// A leading -C <dir> works as it does for git, and it comes before the verb.
		rest, dir := args[1:], []string(nil)
		if rest[0] == "-C" {
			if len(rest) < 3 || rest[1] == "" {
				fprintln(env.Stderr, "usage: vcs git -C <dir> <verb> [args]")
				return ExitUsage
			}
			dir, rest = rest[:2], rest[2:]
		}
		verb, ok := Find("git", rest[0])
		if !ok {
			fprintf(env.Stderr, "vcs: no verb %q %q\n", "git", rest[0])
			return ExitUsage
		}
		env.next = new(string)
		code := gitVerb(ctx, verb, append(dir, rest[1:]...), env)
		hint(verb, code, opts{}, env)
		return code
	}
	if len(args) >= 1 && (args[0] == "lexi" || args[0] == "alex") {
		// lexi and alex pass every argument to lexi. The flag parser would refuse its flags.
		return lexiMain(args[1:], env)
	}
	if len(args) >= 1 && args[0] == "vale" {
		// vale passes every argument to Vale. The flag parser would refuse its flags.
		return valeMain(args[1:], env)
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "version") {
		verb, _ := Find("version", "")
		v := env.Version
		if v == "" {
			v = "dev"
		}
		fprintln(env.Stdout, v)
		hint(verb, ExitOK, opts{}, env)
		return ExitOK
	}
	if len(args) > 0 && args[0] == "help" {
		return help(args[1:], env)
	}
	o, err := parse(feedbackFlagArgs(args))
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitUsage
	}
	noVerb := len(o.pos) > 0 && (o.pos[0] == "attach" || o.pos[0] == "doctor" || o.pos[0] == "guard" || o.pos[0] == "update" || o.pos[0] == "unsubscribe" || o.pos[0] == "mcp")
	if len(o.pos) > 0 && o.pos[0] == "subscribe" {
		// subscribe takes an item, except for its two verbs.
		noVerb = len(o.pos) < 2 || (o.pos[1] != "wait" && o.pos[1] != "list")
	}
	if len(o.pos) < 2 && (len(o.pos) != 1 || !noVerb) {
		fprintln(env.Stderr, "usage: vcs <noun> <verb> [args]. Run: vcs help")
		return ExitUsage
	}
	noun, name, rest := o.pos[0], "", o.pos[1:]
	if !noVerb { // attach, doctor, and update are nouns with no verb
		name, rest = o.pos[1], o.pos[2:]
	}
	if noun == "ci" && name == "artifact" && len(rest) > 0 && rest[0] == "get" {
		name, rest = "artifact get", rest[1:]
	}
	if noun == "pr" && name == "feedback" && len(rest) > 0 && (rest[0] == "list" || rest[0] == "seen") {
		name, rest = "feedback "+rest[0], rest[1:]
	}
	verb, ok := Find(noun, name)
	if !ok {
		fprintf(env.Stderr, "vcs: no verb %q %q\n", noun, name)
		return ExitUsage
	}
	o.pos = rest
	code := dispatch(ctx, verb, o, env)
	hint(verb, code, o, env)
	return code
}

var outcomes = map[int]string{ExitOK: OutOK, ExitFail: OutFail, ExitUsage: OutUsage, ExitLint: OutLint, ExitUnavailable: OutUnavailable, ExitNoSession: OutNoSession}

// watchOutcomes holds the codes that only pr watch gives.
var watchOutcomes = map[int]string{ExitConflict: OutConflict, ExitClosed: OutClosed, ExitTimeout: OutTimeout, ExitBusy: OutBusy}

func hint(v Verb, code int, o opts, env Env) {
	if !env.IsAgent(o.caller) {
		return
	}
	// A code with no outcome gets no text. The success text is for exit 0 only.
	out := outcomes[code]
	if (v.Name == "watch" || v.Name == "events" || v.Key() == "subscribe wait") && watchOutcomes[code] != "" {
		out = watchOutcomes[code]
	}
	h := v.Hints[out]
	if code == ExitFail && env.next != nil && *env.next != "" {
		h = *env.next
	}
	if h != "" {
		fprintf(env.Stderr, "vcs: next: %s\n", h)
	}
}

// valued flags take a value. Every other flag is an error.
var valued = map[string]bool{"vale-config": true, "event": true, "path": true, "line": true, "inline-body": true, "user": true, "title": true, "repo": true, "host": true, "caller": true, "branch": true, "sha": true, "status": true, "limit": true, "tail": true, "o": true, "interval": true, "timeout": true, "body": true, "body-file": true, "head": true, "base": true, "file": true, "state": true, "label": true, "milestone": true, "method": true, "due": true, "desc": true, "add-label": true, "rm-label": true, "live": true, "query": true, "trace": true, "remote": true, "kind": true, "value-file": true, "from-env": true, "ref": true, "input": true, "stale-days": true, "max-mib": true, "sha256": true, "pr": true, "author": true, "auto": true, "daily": true, "result": true, "summary-file": true, "key": true, "target": true, "dir": true, "on": true, "since": true, "until": true, "session": true, "before": true}

// boolean flags take no value.
var boolean = map[string]bool{"agent": true, "human": true, "failed": true, "comment": true, "all": true, "draft": true, "ci": true, "delete-branch": true, "mine": true, "check": true, "dry-run": true, "merge": true, "write": true, "pushed": true, "latest": true, "description": true, "allow-newest": true, "all-authors": true, "new": true, "include-self": true, "json": true, "inline": true, "header": true, "yes": true, "draw": true, "host-wide": true, "follow": true, "graph": true, "no-graph": true, "prerelease": true, "by-agent": true, "publish": true, "stable": true, "replace": true, "with-tag": true, "unzip": true, "no-trace": true}

func parse(args []string) (opts, error) {
	o := opts{flags: map[string]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-o" {
			a = "--o"
		}
		if !strings.HasPrefix(a, "--") {
			o.pos = append(o.pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if boolean[name] {
			// --draft=false must not read as --draft. So refuse a value, even =true.
			if hasVal {
				return o, fmt.Errorf("--%s takes no value", name)
			}
			o.flags[name] = "true"
			continue
		}
		if !valued[name] {
			return o, fmt.Errorf("unknown flag --%s", name)
		}
		// pr watch takes --status with no value. ci runs takes --status <state>.
		if !hasVal && name == "status" && (i+1 >= len(args) || strings.HasPrefix(args[i+1], "--")) {
			o.flags[name] = "true"
			continue
		}
		if !hasVal {
			if i+1 >= len(args) {
				return o, fmt.Errorf("flag --%s needs a value", name)
			}
			i++
			val = args[i]
		}
		o.flags[name] = val
		if name == "input" {
			o.inputs = append(o.inputs, val)
		}
	}
	o.repo, o.host, o.caller = o.flags["repo"], o.flags["host"], o.flags["caller"]
	// --agent and --human are short for --caller.
	for _, name := range []string{"human", "agent"} {
		if o.flags[name] == "true" {
			o.caller = name
		}
	}
	return o, nil
}

func usage(env Env, v Verb) int {
	fprintf(env.Stderr, "usage: %s\n", v.Usage)
	return ExitUsage
}

func intFlag(o opts, name string, def int) (int, bool) {
	s, ok := o.flags[name]
	if !ok {
		return def, true
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

// homeOf names the forge and the repository of a command, as dispatch does.
func homeOf(env Env, o opts) (host, repo string, ok bool) {
	host, repo = o.host, o.repo
	if host != "" && repo != "" {
		return host, repo, true
	}
	if env.RemoteURL == nil {
		return "", "", false
	}
	url, err := env.RemoteURL()
	if err != nil {
		return "", "", false
	}
	h, r, err := forge.ParseRemote(url)
	if err != nil {
		return "", "", false
	}
	if host == "" {
		host = h
	}
	if repo == "" {
		repo = r
	}
	return host, repo, true
}

func dispatch(ctx context.Context, v Verb, o opts, env Env) int {
	asJSON(v, o)
	env.columns = nil
	if o.flags["json"] == "true" {
		env.columns = jsonColumns[v.Noun+" "+v.Name]
	}
	if v.Noun == "debug" {
		return debugVerb(v, o, env)
	}
	if v.Noun == "mcp" {
		return mcpVerb(ctx, v, o, env)
	}
	if v.Noun == "watcher" {
		return watcherVerb(ctx, v, o, env)
	}
	if v.Noun == "hooks" && v.Name == "run" {
		return hooksRun(ctx, v, o, env)
	}
	if v.Noun == "hooks" && v.Name == "check" {
		return hooksCheck(ctx, v, o, env)
	}
	if v.Noun == "hooks" {
		return hooksDetect(ctx, v, o, env)
	}
	if v.Noun == "ci" && v.Name == "notify" {
		return ciNotify(ctx, v, o, env)
	}
	if v.Noun == "lint" {
		return lintVerb(ctx, v, o, env)
	}
	if v.Noun == "guard" {
		return guardVerb(ctx, v, o, env)
	}
	if v.Noun == "check" && v.Name == "screenshots" {
		return checkScreenshots(ctx, v, o, env)
	}
	if v.Noun == "check" {
		return checkAttribution(ctx, v, o, env)
	}
	if v.Noun == "doctor" {
		return doctorVerb(ctx, v, o, env)
	}
	if v.Noun == "docs" && v.Name == "report" {
		return reportVerb(v, o, env)
	}
	if v.Noun == "docs" {
		if len(o.pos) != 1 {
			return usage(env, v)
		}
		names, err := WritePages(o.pos[0])
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		for _, n := range names {
			fprintln(env.Stdout, n)
		}
		return ExitOK
	}

	if v.Noun == "site" {
		if len(o.pos) != 2 {
			return usage(env, v)
		}
		names, err := WriteSite(o.pos[0], o.pos[1])
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		for _, n := range names {
			fprintln(env.Stdout, n)
		}
		return ExitOK
	}

	if v.Noun == "session" {
		return sessionVerb(ctx, v, o, env)
	}
	if v.Noun == "auth" {
		return authVerb(ctx, v, o, env)
	}
	if v.Noun == "update" {
		return updateVerb(ctx, v, o, env)
	}

	isFeedback := v.Noun == "pr" && strings.HasPrefix(v.Name, "feedback ")
	if isFeedback {
		if _, ok := feedbackPRs(o); !ok || len(o.pos) != 0 {
			return usage(env, v)
		}
	}

	// Check the arguments before any call to the server.
	var n int
	var runArg string
	var limit, tail int
	var good bool
	switch v.Key() {
	case "pr status", "pr watch", "pr events", "pr ready", "pr draft", "pr close", "pr rebase":
		if len(o.pos) != 1 {
			return usage(env, v)
		}
		var err error
		if n, err = strconv.Atoi(o.pos[0]); err != nil || n < 1 {
			return usage(env, v)
		}
		if v.Name == "status" && o.flags["header"] == "true" && o.flags["json"] == "true" {
			return usage(env, v)
		}
		if v.Name == "watch" || v.Name == "events" {
			if i, ok := intFlag(o, "interval", 30); !ok || i < 1 {
				return usage(env, v)
			}
			if t, ok := intFlag(o, "timeout", 3600); !ok || t < 1 {
				return usage(env, v)
			}
		}
	case "issue create":
		if len(o.pos) != 1 || (o.flags["body"] == "") == (o.flags["body-file"] == "") {
			return usage(env, v)
		}
		if f := o.flags["body-file"]; f != "" {
			raw, err := readText(env, f)
			if err != nil {
				fprintf(env.Stderr, "vcs: cannot read a body from %s\n", f)
				return ExitUsage
			}
			o.flags["body"] = raw
		}
		if r := guard.Credit(o.pos[0] + "\n" + o.flags["body"]); len(r) > 0 {
			fprintf(env.Stderr, "vcs: guard: %s\n", r[0])
			return ExitLint
		}
		if code := lintText(env, o.pos[0]); code != ExitOK {
			return code
		}
		if code := lintText(env, o.flags["body"]); code != ExitOK {
			return code
		}
		o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
	case "pr list", "issue list":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
		if s := o.flags["state"]; s != "" && s != "open" && s != "closed" && s != "all" {
			return usage(env, v)
		}
		if limit, good = intFlag(o, "limit", 0); !good {
			return usage(env, v)
		}
		if v.Noun == "issue" && o.flags["ci"] != "" {
			return usage(env, v)
		}
	case "issue newer":
		if len(o.pos) != 1 {
			return usage(env, v)
		}
		if m, err := strconv.Atoi(o.pos[0]); err != nil || m < 0 {
			return usage(env, v)
		}
		if s := o.flags["state"]; s != "" && s != "open" && s != "all" {
			return usage(env, v)
		}
		if k := o.flags["kind"]; k != "" && k != "issue" && k != "any" {
			return usage(env, v)
		}
	case "issue top":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
	case "pr deps", "pr waiting":
		if len(o.pos) > 1 || len(o.pos) == 1 && !isNum(o.pos[0]) {
			return usage(env, v)
		}
		if len(o.pos) == 1 {
			n, _ = strconv.Atoi(o.pos[0])
		}
	case "issue view", "issue timeline":
		if len(o.pos) != 1 || !isNum(o.pos[0]) {
			return usage(env, v)
		}
		n, _ = strconv.Atoi(o.pos[0])
	case "pr heal":
		if code := healCheck(env, v, o); code >= 0 {
			return code
		}
	case "pr tick":
		// --dry-run is the default now. It stays so that old calls run. It can not go with --merge.
		if len(o.pos) != 0 || o.flags["merge"] == "true" && o.flags["dry-run"] == "true" {
			return usage(env, v)
		}
	case "pr merge":
		switch o.flags["method"] {
		case "", "merge", "rebase", "rebase-merge", "squash":
		default:
			return usage(env, v)
		}
		if len(o.pos) != 1 || !isNum(o.pos[0]) {
			return usage(env, v)
		}
		n, _ = strconv.Atoi(o.pos[0])
	case "pr statuses":
		if len(o.pos) != 1 || !regexp.MustCompile(`^[0-9A-Za-z._/-]+$`).MatchString(o.pos[0]) {
			return usage(env, v)
		}
	case "ci failed":
		if len(o.pos) != 1 || !regexp.MustCompile(`^([0-9]{1,6}|[0-9A-Fa-f]{7,40})$`).MatchString(o.pos[0]) {
			return usage(env, v)
		}
	case "milestone list", "milestone view", "milestone create":
		if code := milestoneCheck(env, v, o); code >= 0 {
			return code
		}
	case "time add", "time list", "time total", "stopwatch list", "stopwatch records", "stopwatch start", "stopwatch stop", "stopwatch cancel":
		if code := timeCheck(env, v, o); code >= 0 {
			return code
		}
	case "package list", "package upload", "package delete":
		if code := packageCheck(env, v, &o); code >= 0 {
			return code
		}
	case "release list", "release view", "release create", "release edit", "release delete", "release upload", "release download":
		if code := releaseCheck(env, v, &o); code >= 0 {
			return code
		}
	case "pr bind":
		if len(o.pos) > 1 || (len(o.pos) == 1 && (o.flags["branch"] != "" || !isNum(o.pos[0]))) {
			return usage(env, v)
		}
	case "ci dispatch":
		if len(o.pos) != 1 || !workflowFile.MatchString(o.pos[0]) || !refOK(o.flags["ref"]) {
			return usage(env, v)
		}
		if _, err := parseInputs(o.inputs); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return usage(env, v)
		}
	case "workflow dispatch":
		if len(o.pos) != 1 || !workflowFile.MatchString(o.pos[0]) || !refOK(o.flags["ref"]) {
			return usage(env, v)
		}
	case "protection list":
		if len(o.pos) > 1 || (len(o.pos) == 1 && !branchName.MatchString(o.pos[0])) {
			return usage(env, v)
		}
	case "secret list":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
	case "secret set":
		if code := secretSetCheck(env, v, &o); code >= 0 {
			return code
		}
	case "secret delete":
		if len(o.pos) != 1 || !secretName.MatchString(o.pos[0]) {
			return usage(env, v)
		}
	case "runners list":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
	case "label list":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
	case "label create":
		if code := labelCreateCheck(env, v, o); code >= 0 {
			return code
		}
	case "label rename":
		if len(o.pos) != 2 || !isNum(o.pos[0]) || !oneLine(o.pos[1]) {
			return usage(env, v)
		}
	case "board list":
		if len(o.pos) != 0 || (o.flags["state"] != "" && o.flags["state"] != "open" && o.flags["state"] != "closed") {
			return usage(env, v)
		}
	case "board view":
		if len(o.pos) != 1 || !isNum(o.pos[0]) || o.flags["state"] != "" {
			return usage(env, v)
		}
	case "board add", "board move":
		skip := 1
		if v.Name == "move" {
			skip = 2
		}
		if o.flags["state"] != "" || len(o.pos) < skip+1 || !isNum(o.pos[0]) {
			return usage(env, v)
		}
		for _, a := range o.pos[skip:] {
			if !isNum(a) {
				return usage(env, v)
			}
		}
	case "pr edit":
		if len(o.pos) != 1 || (o.flags["body"] != "" && o.flags["body-file"] != "") || (o.flags["title"] == "" && o.flags["body"] == "" && o.flags["body-file"] == "" && o.flags["base"] == "") {
			return usage(env, v)
		}
		var err error
		if n, err = strconv.Atoi(o.pos[0]); err != nil || n < 1 {
			return usage(env, v)
		}
		if f := o.flags["body-file"]; f != "" {
			raw, err := readText(env, f)
			if err != nil {
				fprintf(env.Stderr, "vcs: cannot read a body from %s\n", f)
				return ExitUsage
			}
			o.flags["body"] = raw
		}
		if r := guard.Credit(o.flags["title"] + "\n" + o.flags["body"]); len(r) > 0 {
			fprintf(env.Stderr, "vcs: guard: %s\n", r[0])
			return ExitLint
		}
		if o.flags["title"] != "" {
			if code := lintText(env, o.flags["title"]); code != ExitOK {
				return code
			}
		}
		if o.flags["body"] != "" {
			if code := lintText(env, o.flags["body"]); code != ExitOK {
				return code
			}
			o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
		}
	case "issue edit":
		if len(o.pos) != 1 || !isNum(o.pos[0]) || issueEditEmpty(o) || (o.flags["body"] != "" && o.flags["body-file"] != "") {
			return usage(env, v)
		}
		if s := o.flags["state"]; s != "" && s != "open" && s != "closed" {
			return usage(env, v)
		}
		n, _ = strconv.Atoi(o.pos[0])
		if f := o.flags["body-file"]; f != "" {
			raw, err := readText(env, f)
			if err != nil {
				fprintf(env.Stderr, "vcs: cannot read a body from %s\n", f)
				return ExitUsage
			}
			o.flags["body"] = raw
		}
		if r := guard.Credit(o.flags["title"] + "\n" + o.flags["body"]); len(r) > 0 {
			fprintf(env.Stderr, "vcs: guard: %s\n", r[0])
			return ExitLint
		}
		for _, text := range []string{o.flags["title"], o.flags["body"]} {
			if text == "" {
				continue
			}
			if code := lintText(env, text); code != ExitOK {
				return code
			}
		}
		o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
	case "pr create":
		if len(o.pos) != 1 || o.flags["head"] == "" || (o.flags["body"] == "") == (o.flags["body-file"] == "") {
			return usage(env, v)
		}
		if f := o.flags["body-file"]; f != "" {
			raw, err := readText(env, f)
			if err != nil {
				fprintf(env.Stderr, "vcs: cannot read a body from %s\n", f)
				return ExitUsage
			}
			o.flags["body"] = raw
		}
		if o.flags["base"] == "" {
			o.flags["base"] = "main"
		}
		var refuse []string
		// The script of this checkout decides only for this repo, so --repo keeps the built-in types.
		if g := (gitRunner{ctx: ctx, env: env}); o.flags["repo"] != "" {
			refuse = append(refuse, guard.Branch(o.flags["head"])...)
		} else if r := g.guardBranch(o.flags["head"]); len(r) > 0 {
			refuse = append(refuse, r...)
		} else if guard.Branch(o.flags["head"]) != nil && g.lintBranch(o.flags["head"]) >= 0 {
			return ExitLint
		}
		refuse = append(refuse, guard.Credit(o.pos[0]+"\n"+o.flags["body"])...)
		if len(refuse) > 0 {
			for _, r := range refuse {
				fprintf(env.Stderr, "vcs: guard: %s\n", r)
			}
			return ExitLint
		}
		if code := lintText(env, o.pos[0]); code != ExitOK {
			return code
		}
		if code := lintText(env, o.flags["body"]); code != ExitOK {
			return code
		}
		if code := beforePR(ctx, o.flags["head"], env); code != ExitOK {
			return code
		}
		o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
	case "comment list", "comment delete":
		if len(o.pos) != 1 || !isNum(o.pos[0]) {
			return usage(env, v)
		}
		n, _ = strconv.Atoi(o.pos[0])
	case "pr review":
		code, ok := reviewArgs(env, v, &o)
		if !ok {
			return code
		}
		n, _ = strconv.Atoi(o.pos[0])
	case "thread resolve", "thread unresolve":
		if len(o.pos) != 1 || strings.TrimSpace(o.pos[0]) == "" {
			return usage(env, v)
		}
	case "comment add", "comment edit", "comment reply":
		if len(o.pos) != 1 || (o.flags["body"] == "") == (o.flags["body-file"] == "") {
			return usage(env, v)
		}
		var err error
		if n, err = strconv.Atoi(o.pos[0]); err != nil || n < 1 {
			return usage(env, v)
		}
		if f := o.flags["body-file"]; f != "" {
			var raw []byte
			if f == "-" {
				raw, err = io.ReadAll(env.Stdin)
			} else {
				raw, err = os.ReadFile(f)
			}
			if err != nil || strings.TrimSpace(string(raw)) == "" {
				fprintf(env.Stderr, "vcs: cannot read a comment text from %s\n", f)
				return ExitUsage
			}
			o.flags["body"] = string(raw)
		}
		if code := lintText(env, o.flags["body"]); code != ExitOK {
			return code
		}
		o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
	case "ci runs":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
		if limit, good = intFlag(o, "limit", 20); !good {
			return usage(env, v)
		}
		if s := o.flags["sha"]; s != "" && !regexp.MustCompile(`^[0-9A-Fa-f]{4,64}$`).MatchString(s) {
			return usage(env, v)
		}
	case "ci artifact get":
		if len(o.pos) < 1 || len(o.pos) > 2 || (o.flags["all"] == "true") != (len(o.pos) == 1) {
			return usage(env, v)
		}
		runArg = o.pos[0]
		if o.flags["all"] == "true" {
			if st, err := os.Stat(o.flags["o"]); o.flags["o"] != "" && (err != nil || !st.IsDir()) {
				fprintf(env.Stderr, "vcs: %s is not a directory\n", o.flags["o"])
				return ExitUsage
			}
		} else if name := o.pos[1]; name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
			fprintln(env.Stderr, "vcs: an artifact name has no path separator")
			return ExitUsage
		}
	case "ci watch":
		i, iok := intFlag(o, "interval", 30)
		t, tok := intFlag(o, "timeout", 3600)
		if len(o.pos) > 1 || !iok || i < 1 || !tok || t < 1 {
			return usage(env, v)
		}
	case "ci graph":
		if len(o.pos) > 1 || (len(o.pos) == 1 && o.flags["branch"] != "") {
			return usage(env, v)
		}
		if len(o.pos) == 1 {
			runArg = o.pos[0]
		}
	case "ci jobs", "ci rerun", "ci artifacts":
		if len(o.pos) != 1 || (o.flags["graph"] == "true" && o.flags["no-graph"] == "true") {
			return usage(env, v)
		}
		runArg = o.pos[0]
		if v.Name == "jobs" && o.flags["failed"] != "" {
			return usage(env, v)
		}
	case "attach":
		if len(o.pos) < 2 {
			return usage(env, v)
		}
		var err error
		if n, err = strconv.Atoi(o.pos[0]); err != nil || n < 1 {
			return usage(env, v)
		}
		for _, f := range o.pos[1:] {
			st, err := os.Lstat(f)
			if err != nil || !st.Mode().IsRegular() {
				fprintf(env.Stderr, "vcs: %s is not a plain file\n", f)
				return ExitUsage
			}
		}
	case "ci log":
		if len(o.pos) != 1 {
			return usage(env, v)
		}
		var err error
		if n, err = strconv.Atoi(o.pos[0]); err != nil || n < 1 {
			return usage(env, v)
		}
		if tail, good = intFlag(o, "tail", 0); !good {
			return usage(env, v)
		}
	}

	// The records are on this machine, so the verb needs no remote and no driver.
	if v.Key() == "stopwatch records" {
		return stopwatchRecords(env)
	}

	host, repo := o.host, o.repo
	if repo == "" || host == "" {
		url, err := env.RemoteURL()
		if err != nil {
			fprintf(env.Stderr, "vcs: no home remote. Pass --repo owner/name and --host. %v\n", err)
			if isFeedback {
				return ExitUsage
			}
			return ExitFail
		}
		h, r, err := forge.ParseRemote(url)
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		if host == "" {
			host = h
		}
		if repo == "" {
			repo = r
		}
	}

	// A run address names its own repo. It beats the remote.
	var runIndex int64
	if runArg != "" {
		if m := runURLRe.FindStringSubmatch(runArg); m != nil {
			host, repo = m[1], m[2]
			runIndex, _ = strconv.ParseInt(m[3], 10, 64)
		} else if id, err := strconv.ParseInt(runArg, 10, 64); err == nil && id > 0 {
			runIndex = -id
		} else {
			return usage(env, v)
		}
	}

	if v.Key() == "pr feedback seen" {
		return feedbackSeen(ctx, env, repo)
	}
	// The list of subscriptions is on this machine, so these verbs need no driver.
	switch v.Key() {
	case "subscribe", "unsubscribe":
		return subscribeChange(ctx, v, env, o, host, repo)
	case "subscribe list":
		return subscribeList(ctx, v, env, o, host, repo)
	}
	c, err := env.NewClient(host, repo)
	if err != nil {
		fprintf(env.Stderr, "vcs: %s: %v\n", host, err)
		if errors.Is(err, forge.ErrUnsupported) {
			return ExitUnavailable
		}
		return ExitFail
	}
	if v.Key() == "subscribe wait" {
		return subscribeWait(ctx, v, c, env, o, host, repo)
	}
	if v.Key() == "pr feedback list" {
		return feedbackList(ctx, c, env, o, repo)
	}
	switch v.Key() {
	case "stopwatch start", "stopwatch stop", "stopwatch cancel":
		return stopwatchChange(ctx, v, c, env, o, host, repo)
	}
	o.atHost, o.atRepo = host, repo
	code := call(ctx, v, c, env, o, n, limit, tail, runIndex)
	noToken(ctx, env, host, repo, code)
	return code
}

var runURLRe = regexp.MustCompile(`^https?://([^/]+)/([^/]+/[^/]+)/actions/runs/([0-9]+)(?:/.*)?$`)

// resolveRun turns the run argument into a run id. A negative value is an id already.
// A positive value is the index from a run address, and the id is in the newest 250 runs.
func resolveRun(ctx context.Context, c forge.Client, runIndex int64) (int64, error) {
	if runIndex < 0 {
		return -runIndex, nil
	}
	runs, err := c.CIRuns(ctx, forge.RunFilter{Limit: 250})
	if err != nil {
		return 0, err
	}
	for _, r := range runs {
		if r.Index == runIndex || strings.HasSuffix(r.URL, "/actions/runs/"+strconv.FormatInt(runIndex, 10)) {
			return r.ID, nil
		}
	}
	return 0, fmt.Errorf("run number %d is not in the newest 250 runs", runIndex)
}

// ruleSourceNote tells the reader that a lint rule comes from the config of the project, not from
// vcs. vcs only runs the checkers and reports what they find.
const ruleSourceNote = "vcs: note: vcs set none of these rules. Your .vale.ini or .alexrc chose them. To change a rule, edit that config"

// lintText runs the checkers on a text that a verb is about to send. A finding gives exit 65,
// and so does a checker that cannot run, because a text that no checker saw must not go out. An
// AI credit line stops here too, so that no verb can send one.
func lintText(env Env, text string) int {
	if r := guard.Credit(text); len(r) > 0 {
		fprintf(env.Stderr, "vcs: guard: %s. Nothing was sent\n", r[0])
		return ExitLint
	}
	if len(env.Checkers) == 0 {
		return ExitOK
	}
	fs, err := lint.Run(text, env.Checkers...)
	stops, advice := 0, 0
	for _, f := range fs {
		if env.Advisory != nil && env.Advisory(f) {
			advice++
			fprintf(env.Stderr, "vcs: lint: advisory: %s\n", f)
			continue
		}
		stops++
		fprintf(env.Stderr, "vcs: lint: %s\n", f)
	}
	if err != nil {
		fprintf(env.Stderr, "vcs: lint: %v\n", err)
		return ExitLint
	}
	if stops > 0 {
		fprintf(env.Stderr, "vcs: lint: %d finding(s). Nothing was sent\n", stops)
		fprintln(env.Stderr, ruleSourceNote)
		return ExitLint
	}
	if advice > 0 {
		fprintf(env.Stderr, "vcs: lint: %d advisory finding(s). They don't stop the send\n", advice)
	}
	return ExitOK
}

func fail(env Env, err error) int {
	// An error can quote the answer of the server.
	fprintf(env.Stderr, "vcs: %s\n", cleanText(err.Error()))
	if errors.Is(err, forge.ErrNoSession) {
		return ExitNoSession
	}
	if errors.Is(err, forge.ErrUnsupported) {
		return ExitUnavailable
	}
	var fe *forge.Error
	if errors.As(err, &fe) && fe.Status == 501 {
		return ExitUnavailable
	}
	if fe != nil && fe.Status == 401 {
		fprintf(env.Stderr, "vcs: the server accepted no token. To fix it, %s\n", adviceSetup)
	}
	return ExitFail
}

func field(s string) string {
	return cleanText(strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s))
}

// commentLine puts a comment on one line. Each newline becomes the two characters \n.
func commentLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return cleanText(strings.NewReplacer("\n", `\n`, "\r", " ").Replace(s))
}

func row(env Env, cols ...string) {
	if env.columns != nil {
		jsonRow(env, rowFields(env.columns, cols)...)
		return
	}
	for i := range cols {
		cols[i] = field(cols[i])
	}
	fprintln(env.Stdout, strings.Join(cols, "\t"))
}

// refuseClosed reads the state of a pull request. For a closed or merged one it prints a message
// and returns ExitFail, so the verb never reports a change that did not happen.
func refuseClosed(ctx context.Context, c forge.Client, env Env, verb string, n int) int {
	s, err := c.PRStatus(ctx, n)
	if err != nil {
		return fail(env, err)
	}
	if s.State == "closed" || s.State == "merged" {
		fprintf(env.Stderr, "vcs: pull request %d is %s, so pr %s changes nothing\n", n, s.State, verb)
		return ExitFail
	}
	return ExitOK
}

func call(ctx context.Context, v Verb, c forge.Client, env Env, o opts, n, limit, tail int, runIndex int64) int {
	switch v.Key() {
	case "ci watch":
		return ciWatch(ctx, c, env, o)
	case "pr watch":
		return watch(ctx, c, env, n, o)
	case "pr events":
		return events(ctx, c, env, n, o)
	case "pr status":
		s, err := c.PRStatus(ctx, n)
		if err != nil {
			return fail(env, err)
		}
		cols := []string{s.State, strconv.FormatBool(s.Draft), strconv.FormatBool(s.Mergeable),
			strings.Join(s.ConflictedFiles, ","), s.CI, s.HeadSHA, s.URL}
		if o.flags["pushed"] == "true" {
			ct, ok := c.(forge.CommitTimer)
			if !ok {
				fprintln(env.Stderr, "vcs: this driver cannot read the commit time")
				return ExitUnavailable
			}
			when, err := ct.CommitTime(ctx, s.HeadSHA)
			if err != nil {
				return fail(env, err)
			}
			cols = append(cols, when)
		}
		switch {
		case o.flags["json"] == "true":
			obj := struct {
				State          string   `json:"state"`
				Draft          bool     `json:"draft"`
				Mergeable      bool     `json:"mergeable"`
				ConflictedFile []string `json:"conflicted_files"`
				CI             string   `json:"ci"`
				HeadSHA        string   `json:"head_sha"`
				URL            string   `json:"url"`
				Pushed         string   `json:"pushed,omitempty"`
			}{s.State, s.Draft, s.Mergeable, append([]string{}, s.ConflictedFiles...), s.CI, s.HeadSHA, s.URL, ""}
			if len(cols) > 7 {
				obj.Pushed = cols[7]
			}
			b, err := json.Marshal(obj)
			if err != nil {
				return fail(env, err)
			}
			fprintln(env.Stdout, string(b))
		case o.flags["header"] == "true":
			names := []string{"state", "draft", "mergeable", "conflicted_files", "ci", "head_sha", "url"}
			if len(cols) > 7 {
				names = append(names, "pushed")
			}
			row(env, names...)
			row(env, cols...)
		default:
			row(env, cols...)
		}
	case "ci runs":
		runs, err := c.CIRuns(ctx, forge.RunFilter{Branch: o.flags["branch"], SHA: o.flags["sha"], Status: o.flags["status"], Limit: limit})
		if err != nil {
			return fail(env, err)
		}
		for _, r := range runs {
			if o.flags["json"] == "true" {
				jsonRow(env, column{"id", r.ID}, column{"index", r.Index}, column{"status", r.Status}, column{"branch", r.Ref},
					column{"sha", r.SHA}, column{"title", r.Title}, column{"url", r.URL})
				continue
			}
			row(env, strconv.FormatInt(r.ID, 10), strconv.FormatInt(r.Index, 10), r.Status, r.Ref, r.SHA, r.Title, r.URL)
		}
	case "ci graph":
		return ciGraph(ctx, c, env, o, runIndex)
	case "ci jobs":
		id, err := resolveRun(ctx, c, runIndex)
		if err != nil {
			return fail(env, err)
		}
		jobs, err := c.CIJobs(ctx, id)
		if err != nil {
			return fail(env, err)
		}
		asJSON := o.flags["json"] == "true"
		if !asJSON && wantGraph(env, o) {
			printGraph(ctx, c, env, id, jobs)
		} else {
			for _, j := range jobs {
				note := ""
				if j.NoLog {
					note = "no-log"
				}
				if asJSON {
					jsonRow(env, column{"kind", "job"}, column{"id", j.ID}, column{"name", j.Name}, column{"status", j.Status},
						column{"attempt", j.Attempt}, column{"note", note})
					continue
				}
				row(env, strconv.FormatInt(j.ID, 10), j.Name, j.Status, strconv.Itoa(j.Attempt), note)
			}
		}
		// The server ties an artifact to the run. A host without artifacts adds no row.
		arts, err := c.CIArtifacts(ctx, id)
		if err != nil && !errors.Is(err, forge.ErrUnsupported) {
			fprintf(env.Stderr, "vcs: the artifact list failed: %v\n", err)
		}
		for _, a := range arts {
			cols := artifactCols(a)
			if asJSON {
				jsonRow(env, column{"kind", "artifact"}, column{"id", a.ID}, column{"name", a.Name}, column{"size", a.Size}, column{"note", cols[3]})
				continue
			}
			row(env, append([]string{"artifact"}, cols...)...)
		}
	case "ci artifacts":
		id, err := resolveRun(ctx, c, runIndex)
		if err != nil {
			return fail(env, err)
		}
		arts, err := c.CIArtifacts(ctx, id)
		if err != nil {
			return fail(env, err)
		}
		for _, a := range arts {
			row(env, artifactCols(a)...)
		}
	case "ci artifact get":
		return artifactGet(ctx, c, env, o, runIndex)
	case "ci rerun":
		id, err := resolveRun(ctx, c, runIndex)
		if err != nil {
			return fail(env, err)
		}
		if err := c.CIRerun(ctx, id, o.flags["failed"] == "true"); err != nil {
			return fail(env, err)
		}
		fprintf(env.Stdout, "rerun\t%d\n", id)
	case "attach":
		var text string
		if o.flags["comment"] == "true" {
			title := o.flags["title"]
			if title == "" {
				title = "Screenshots"
			}
			text = title
			if code := lintText(env, text); code != ExitOK {
				return code
			}
		}
		assets, err := c.Attach(ctx, n, o.pos[1:])
		for _, a := range assets {
			row(env, a.Name, a.URL)
		}
		if err != nil {
			if i := len(assets); i < len(o.pos[1:]) && !errors.Is(err, forge.ErrUnsupported) {
				fprintf(env.Stderr, "vcs: the upload of %s failed\n", filepath.Base(o.pos[1+i]))
			}
			return fail(env, err)
		}
		if o.flags["comment"] == "true" {
			var b strings.Builder
			b.WriteString(text + "\n")
			for _, a := range assets {
				fmt.Fprintf(&b, "\n![%s](%s)", a.Name, a.URL)
			}
			if _, _, err := c.Comment(ctx, n, b.String()); err != nil {
				fprintf(env.Stderr, "vcs: the comment failed: %v\n", err)
				return ExitFail
			}
			fprintln(env.Stdout, "comment posted")
		}
	case "issue create":
		num, addr, err := c.CreateIssue(ctx, o.pos[0], o.flags["body"])
		if err != nil {
			return fail(env, err)
		}
		row(env, strconv.Itoa(num), addr)
	case "pr ready":
		if code := refuseClosed(ctx, c, env, v.Name, n); code != ExitOK {
			return code
		}
		if err := c.PRReady(ctx, n); err != nil {
			return fail(env, err)
		}
		row(env, "ready", strconv.Itoa(n))
	case "pr draft", "pr close", "pr rebase":
		sc, ok := c.(forge.PRStateChanger)
		if !ok {
			fprintf(env.Stderr, "vcs: this host has no pr %s yet\n", v.Name)
			return ExitUnavailable
		}
		switch v.Name {
		case "draft":
			if code := refuseClosed(ctx, c, env, v.Name, n); code != ExitOK {
				return code
			}
			if err := sc.PRDraft(ctx, n); err != nil {
				return fail(env, err)
			}
			row(env, "draft", strconv.Itoa(n))
		case "close":
			if err := sc.PRClose(ctx, n); err != nil {
				return fail(env, err)
			}
			row(env, "closed", strconv.Itoa(n))
		case "rebase":
			ticked, err := sc.PRRebase(ctx, n)
			if err != nil {
				return fail(env, err)
			}
			if ticked {
				fprintln(env.Stdout, "ok")
			} else {
				fprintln(env.Stdout, "already")
			}
		}
	case "pr deps":
		return depsVerb(ctx, c, env, o, n)
	case "pr waiting":
		return waitingVerb(ctx, c, env, o, n)
	case "pr list":
		rd, ok := c.(forge.Reader)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no pr list yet")
			return ExitUnavailable
		}
		prs, err := rd.PRList(ctx, listFilter(o, limit))
		if err != nil {
			return fail(env, err)
		}
		for _, p := range prs {
			ci := ""
			if o.flags["ci"] == "true" {
				s, err := c.PRStatus(ctx, p.Number)
				if err != nil {
					return fail(env, err)
				}
				ci = s.CI
			}
			if o.flags["json"] == "true" {
				jsonRow(env, column{"number", p.Number}, column{"title", p.Title}, column{"head", p.Head}, column{"base", p.Base},
					column{"mergeable", p.Mergeable}, column{"ci", ci}, column{"labels", append([]string{}, p.Labels...)}, column{"milestone", p.Milestone})
				continue
			}
			row(env, strconv.Itoa(p.Number), p.Title, p.Head, p.Base, strconv.FormatBool(p.Mergeable), ci,
				strings.Join(p.Labels, ","), p.Milestone)
		}
	case "issue list":
		rd, ok := c.(forge.Reader)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no issue list yet")
			return ExitUnavailable
		}
		is, err := rd.IssueList(ctx, listFilter(o, limit))
		if err != nil {
			return fail(env, err)
		}
		for _, i := range is {
			if o.flags["json"] == "true" {
				jsonRow(env, column{"number", i.Number}, column{"title", i.Title}, column{"state", i.State},
					column{"labels", append([]string{}, i.Labels...)}, column{"milestone", i.Milestone})
				continue
			}
			row(env, strconv.Itoa(i.Number), i.Title, i.State, strings.Join(i.Labels, ","), i.Milestone)
		}
	case "issue view":
		rd, ok := c.(forge.Reader)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no issue view yet")
			return ExitUnavailable
		}
		i, err := rd.IssueView(ctx, n)
		if err != nil {
			return fail(env, err)
		}
		id := ""
		if i.ID != 0 {
			id = strconv.FormatInt(i.ID, 10)
		}
		if o.flags["json"] == "true" {
			issueJSON(env, i)
			break
		}
		row(env, strconv.Itoa(i.Number), i.Title, i.State, strings.Join(i.Labels, ","), i.Milestone, id, i.URL)
		text := func(s string) string { return strings.TrimRight(cleanText(s), "\n") }
		fprintf(env.Stdout, "\n%s\n", text(i.Body))
		for _, cm := range i.Comments {
			fprintf(env.Stdout, "\ncomment\t%s\t%s\n%s\n", field(cm.Author), field(cm.Created), text(cm.Body))
		}
	case "ci failed":
		return ciFailed(ctx, c, env, o.pos[0])
	case "pr bind":
		return prBind(ctx, c, env, o)
	case "package list", "package upload", "package delete":
		return packageRun(ctx, c, env, v, o)
	case "release list", "release view", "release create", "release edit", "release delete", "release upload", "release download":
		return releaseRun(ctx, c, env, v, o)
	case "pr statuses":
		return prStatuses(ctx, c, env, o)
	case "issue newer", "issue top":
		nw, ok := c.(forge.Newer)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no issue index list yet")
			return ExitUnavailable
		}
		if v.Name == "top" {
			top, err := nw.TopIndex(ctx)
			if err != nil {
				return fail(env, err)
			}
			row(env, strconv.Itoa(top))
			break
		}
		mark, _ := strconv.Atoi(o.pos[0])
		state := o.flags["state"]
		if state == "" {
			state = "open"
		}
		items, err := nw.IssuesNewer(ctx, mark, state, o.flags["kind"] == "any")
		if err != nil {
			return fail(env, err)
		}
		for _, it := range items {
			row(env, strconv.Itoa(it.Number), it.Kind, it.Author, it.Title)
		}
	case "issue timeline":
		t, ok := c.(forge.Timeliner)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no issue timeline yet")
			return ExitUnavailable
		}
		evs, err := t.IssueTimeline(ctx, n)
		if err != nil {
			return fail(env, err)
		}
		for _, e := range evs {
			row(env, strconv.FormatInt(e.ID, 10), e.Created, e.Type, e.User, e.Detail)
		}
	case "pr heal":
		return heal(ctx, c, env, o)
	case "pr tick":
		return tick(ctx, c, env, o.flags["merge"] == "true")
	case "pr merge":
		m, ok := c.(forge.PRMerger)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no pr merge yet")
			return ExitUnavailable
		}
		err := m.PRMerge(ctx, n, forge.PRMerge{Method: o.flags["method"], DeleteBranch: o.flags["delete-branch"] != ""})
		// The merge happened, so a branch that stays is a note and not a failure.
		var kept *forge.BranchKept
		if err != nil && !errors.As(err, &kept) {
			return fail(env, err)
		}
		row(env, "merged", strconv.Itoa(n))
		if kept != nil {
			fprintln(env.Stderr, "vcs: "+kept.Error())
		}
	case "pr edit":
		ed, ok := c.(forge.PREditor)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no pr edit yet")
			return ExitUnavailable
		}
		var in forge.PREdit
		if t := o.flags["title"]; t != "" {
			in.Title = &t
		}
		if b := o.flags["body"]; b != "" {
			in.Body = &b
		}
		if b := o.flags["base"]; b != "" {
			in.Base = &b
		}
		if err := ed.PREdit(ctx, n, in); err != nil {
			return fail(env, err)
		}
		row(env, "edited", strconv.Itoa(n))
	case "milestone list", "milestone view", "milestone create":
		mm, ok := c.(forge.MilestoneManager)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no milestone support yet")
			return ExitUnavailable
		}
		switch v.Name {
		case "list":
			state := o.flags["state"]
			if state == "" {
				state = "open"
			}
			ms, err := mm.MilestoneList(ctx, state)
			if err != nil {
				return fail(env, err)
			}
			for _, m := range ms {
				if o.flags["json"] == "true" {
					jsonRow(env, column{"id", m.ID}, column{"title", m.Title}, column{"state", m.State}, column{"open", m.Open}, column{"closed", m.Closed}, column{"due", m.Due})
					continue
				}
				row(env, strconv.FormatInt(m.ID, 10), m.Title, m.State, strconv.Itoa(m.Open), strconv.Itoa(m.Closed), m.Due)
			}
		case "view":
			m, err := mm.MilestoneView(ctx, o.pos[0])
			if err != nil {
				return fail(env, err)
			}
			if o.flags["json"] == "true" {
				jsonRow(env, column{"id", m.ID}, column{"title", m.Title}, column{"state", m.State}, column{"open", m.Open},
					column{"closed", m.Closed}, column{"due", m.Due}, column{"description", m.Description})
				break
			}
			desc := strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\n`).Replace(m.Description)
			row(env, strconv.FormatInt(m.ID, 10), m.Title, m.State, strconv.Itoa(m.Open), strconv.Itoa(m.Closed), m.Due, desc)
		case "create":
			if err := mm.MilestoneCreate(ctx, o.pos[0], o.flags["due"], o.flags["desc"]); err != nil {
				return fail(env, err)
			}
			row(env, "created", o.pos[0])
		}
	case "issue edit":
		ed, ok := c.(forge.IssueEditor)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no issue edit yet")
			return ExitUnavailable
		}
		if err := ed.IssueEdit(ctx, n, issueEditInput(o)); err != nil {
			return fail(env, err)
		}
		row(env, "edited", strconv.Itoa(n))
	case "time add", "time list", "time total":
		tt, ok := c.(forge.TimeTracker)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no time tracking yet")
			return ExitUnavailable
		}
		switch v.Noun + " " + v.Name {
		case "time add":
			n, _ := strconv.Atoi(o.pos[0])
			secs, _ := parseDuration(o.pos[1])
			total, err := tt.TimeAdd(ctx, n, secs)
			if err != nil {
				return fail(env, err)
			}
			if total < 0 {
				fprintln(env.Stderr, "vcs: the time is logged, but the new total could not be read")
				row(env, "ok")
			} else {
				row(env, "ok", strconv.FormatInt(total, 10), hms(total))
			}
		case "time list", "time total":
			n := 0
			if len(o.pos) == 1 {
				n, _ = strconv.Atoi(o.pos[0])
			}
			es, err := tt.TimeList(ctx, n, o.flags["mine"] == "true")
			if err != nil {
				return fail(env, err)
			}
			if v.Name == "total" {
				var total int64
				for _, e := range es {
					total += e.Seconds
				}
				row(env, strconv.FormatInt(total, 10), hms(total))
				break
			}
			for _, e := range es {
				issue := ""
				if e.Issue > 0 {
					issue = strconv.Itoa(e.Issue)
				}
				if o.flags["json"] == "true" {
					jsonRow(env, column{"id", e.ID}, column{"user", e.User}, column{"seconds", e.Seconds}, column{"created", e.Created}, column{"issue", e.Issue})
					continue
				}
				row(env, strconv.FormatInt(e.ID, 10), e.User, strconv.FormatInt(e.Seconds, 10), e.Created, issue)
			}
		}
	case "stopwatch list":
		return stopwatchList(ctx, c, env, o)
	case "ci dispatch":
		return ciDispatch(ctx, c, o, env)
	case "workflow dispatch":
		wd, ok := c.(forge.WorkflowDispatcher)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no workflow dispatch yet")
			return ExitUnavailable
		}
		if err := wd.WorkflowDispatch(ctx, o.pos[0], o.flags["ref"]); err != nil {
			return fail(env, err)
		}
		fprintln(env.Stdout, "ok")
	case "protection list":
		pl, ok := c.(forge.ProtectionLister)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no protection list yet")
			return ExitUnavailable
		}
		ps, err := pl.ProtectionList(ctx)
		if err != nil {
			return fail(env, err)
		}
		for _, p := range ps {
			if len(o.pos) == 1 && !protectionCovers(p.Rule, o.pos[0]) {
				continue
			}
			admins := "no"
			if p.Admins {
				admins = "yes"
			}
			if o.flags["json"] == "true" {
				jsonRow(env, column{"rule", p.Rule}, column{"contexts", append([]string{}, p.Contexts...)}, column{"approvals", p.Approvals}, column{"push", p.Push}, column{"admins", p.Admins})
				continue
			}
			row(env, p.Rule, strings.Join(p.Contexts, ","), strconv.Itoa(p.Approvals), p.Push, admins)
		}
	case "secret list", "secret set", "secret delete":
		sm, ok := c.(forge.SecretManager)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no secret verbs yet")
			return ExitUnavailable
		}
		switch v.Name {
		case "list":
			ss, err := sm.SecretList(ctx)
			if err != nil {
				return fail(env, err)
			}
			for _, s := range ss {
				if o.flags["json"] == "true" {
					jsonRow(env, column{"name", s.Name}, column{"created", s.Created})
					continue
				}
				row(env, s.Name, s.Created)
			}
		case "set":
			if err := sm.SecretSet(ctx, o.pos[0], o.flags["value"]); err != nil {
				return fail(env, err)
			}
			fprintln(env.Stdout, "ok")
		default:
			if err := sm.SecretDelete(ctx, o.pos[0]); err != nil {
				return fail(env, err)
			}
			fprintln(env.Stdout, "ok")
		}
	case "runners list":
		rl, ok := c.(forge.RunnerLister)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no runner list yet")
			return ExitUnavailable
		}
		rs, err := rl.RunnerList(ctx)
		if err != nil {
			return fail(env, err)
		}
		for _, r := range rs {
			if o.flags["json"] == "true" {
				jsonRow(env, column{"id", r.ID}, column{"name", r.Name}, column{"status", r.Status}, column{"labels", append([]string{}, r.Labels...)}, column{"uuid", r.UUID}, column{"version", r.Version})
				continue
			}
			row(env, strconv.FormatInt(r.ID, 10), r.Name, r.Status, strings.Join(r.Labels, ","), r.UUID, r.Version)
		}
	case "label list", "label create", "label rename":
		lm, ok := c.(forge.LabelManager)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no label support yet")
			return ExitUnavailable
		}
		switch v.Name {
		case "list":
			ls, err := lm.LabelList(ctx)
			if err != nil {
				return fail(env, err)
			}
			for _, l := range ls {
				if o.flags["json"] == "true" {
					jsonRow(env, column{"id", l.ID}, column{"name", l.Name}, column{"color", l.Color}, column{"description", l.Description})
					continue
				}
				row(env, strconv.FormatInt(l.ID, 10), l.Name, l.Color, l.Description)
			}
		case "create":
			if err := lm.LabelCreate(ctx, o.pos[0], o.pos[1], o.flags["desc"]); err != nil {
				return fail(env, err)
			}
			row(env, "created", o.pos[0])
		case "rename":
			id, _ := strconv.ParseInt(o.pos[0], 10, 64)
			if err := lm.LabelRename(ctx, id, o.pos[1]); err != nil {
				return fail(env, err)
			}
			row(env, "renamed", o.pos[0], o.pos[1])
		}
	case "board list":
		bs, err := c.BoardList(ctx, o.flags["state"] == "closed")
		if err != nil {
			return fail(env, err)
		}
		for _, b := range bs {
			row(env, b.ID, b.Title, b.URL)
		}
	case "board view":
		cs, err := c.BoardView(ctx, o.pos[0])
		if err != nil {
			return fail(env, err)
		}
		for _, k := range cs {
			row(env, k.ColumnID, k.Column, k.ItemID, strconv.Itoa(k.Number), k.Title)
		}
	case "board add", "board move":
		skip := 1
		if v.Name == "move" {
			skip = 2
		}
		var nums []int
		for _, a := range o.pos[skip:] {
			x, _ := strconv.Atoi(a)
			nums = append(nums, x)
		}
		var err error
		if v.Name == "add" {
			err = c.BoardAdd(ctx, o.pos[0], nums)
		} else {
			err = c.BoardMove(ctx, o.pos[0], o.pos[1], nums)
		}
		if err != nil {
			return fail(env, err)
		}
		fprintln(env.Stdout, "ok")
	case "pr create":
		num, addr, err := c.CreatePR(ctx, forge.NewPR{Title: o.pos[0], Body: o.flags["body"], Head: o.flags["head"], Base: o.flags["base"], Draft: o.flags["draft"] == "true"})
		if err != nil {
			return fail(env, err)
		}
		row(env, strconv.Itoa(num), addr)
		// Another repo needs its flags, or the command would watch this one.
		where := ""
		if o.host != "" {
			where += " --host " + o.host
		}
		if o.repo != "" {
			where += " --repo " + o.repo
		}
		sayWatch(env, fmt.Sprintf("vcs pr watch %d%s", num, where))
		if host, repo, ok := homeOf(env, o); ok {
			autoSubscribe(ctx, env, host, repo, subscription{Kind: "pr", Key: strconv.Itoa(num), Branch: o.flags["head"]})
		}
	case "comment add":
		id, addr, err := c.Comment(ctx, n, o.flags["body"])
		if err != nil {
			return fail(env, err)
		}
		row(env, strconv.FormatInt(id, 10), addr)
	case "pr review":
		rv, ok := c.(forge.Reviewer)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no review support yet")
			return ExitUnavailable
		}
		line, _ := strconv.Atoi(o.flags["line"])
		id, addr, err := rv.PRReview(ctx, n, forge.NewReview{Event: o.flags["event"], Body: o.flags["body"],
			Path: o.flags["path"], Line: line, InlineBody: o.flags["inline-body"]})
		if err != nil {
			return fail(env, err)
		}
		row(env, strconv.FormatInt(id, 10), addr)
	case "comment reply":
		tr, ok := c.(forge.ThreadReplier)
		if !ok {
			fprintln(env.Stderr, "vcs: this host can't reply inside a review thread")
			return ExitUnavailable
		}
		id, addr, err := tr.ReplyInline(ctx, int64(n), o.flags["body"])
		if err != nil {
			return fail(env, err)
		}
		row(env, strconv.FormatInt(id, 10), addr)
	case "thread resolve", "thread unresolve":
		tm, ok := c.(forge.ThreadManager)
		if !ok {
			fprintln(env.Stderr, "vcs: this host can't resolve a review thread")
			return ExitUnavailable
		}
		if err := tm.ThreadResolve(ctx, o.pos[0], v.Name == "resolve"); err != nil {
			return fail(env, err)
		}
		fprintln(env.Stdout, "ok")
	case "comment list", "comment edit", "comment delete":
		cm, ok := c.(forge.CommentManager)
		if !ok {
			fprintln(env.Stderr, "vcs: this host has no comment support yet")
			return ExitUnavailable
		}
		switch v.Name {
		case "list":
			rows, err := cm.CommentList(ctx, n)
			if err != nil {
				return fail(env, err)
			}
			for _, r := range rows {
				if o.flags["json"] == "true" {
					jsonRow(env, column{"id", r.ID}, column{"author", r.Author}, column{"created", r.Created}, column{"body", r.Body}, column{"updated", r.Updated})
					continue
				}
				row(env, strconv.FormatInt(r.ID, 10), r.Author, r.Created, commentLine(r.Body), r.Updated)
			}
		case "edit":
			err := changeComment(c, cm, o.flags["inline"] == "true",
				func(m forge.CommentManager) error { return m.CommentEdit(ctx, int64(n), o.flags["body"]) },
				func(m forge.InlineCommentManager) error { return m.InlineEdit(ctx, int64(n), o.flags["body"]) })
			if err != nil {
				return fail(env, err)
			}
			fprintln(env.Stdout, "ok")
		case "delete":
			err := changeComment(c, cm, o.flags["inline"] == "true",
				func(m forge.CommentManager) error { return m.CommentDelete(ctx, int64(n)) },
				func(m forge.InlineCommentManager) error { return m.InlineDelete(ctx, prFlag(o), int64(n)) })
			if err != nil {
				return fail(env, err)
			}
			fprintln(env.Stdout, "ok")
		}
	case "ci log":
		text, err := c.CILog(ctx, int64(n))
		if errors.Is(err, forge.ErrNoLog) {
			fprintf(env.Stderr, "vcs: job %d has no log. A wrapper job, which calls a reusable workflow, has none. Run vcs ci jobs on the run. A job marked no-log is a wrapper. Read the log of the called job\n", n)
			return ExitFail
		}
		if err != nil {
			return fail(env, err)
		}
		text = cleanText(ansiRe.ReplaceAllString(text, ""))
		text = strings.TrimRight(text, "\n")
		if text == "" {
			return ExitOK
		}
		lines := strings.Split(text, "\n")
		if tail > 0 && len(lines) > tail {
			lines = lines[len(lines)-tail:]
		}
		fprintln(env.Stdout, strings.Join(lines, "\n"))
	}
	return ExitOK
}

func baseURL(env Env, host string) string {
	if env.BaseURL != nil {
		return env.BaseURL(host)
	}
	return "https://" + host
}

// sessionVerb runs the verbs of the session noun. They need no driver.
func sessionVerb(ctx context.Context, v Verb, o opts, env Env) int {
	if (v.Name != "login" && len(o.pos) != 0) || (v.Name == "import" && len(o.pos) != 0) {
		return usage(env, v)
	}
	host := o.host
	if host == "" {
		url, err := env.RemoteURL()
		if err == nil {
			host, _, err = forge.ParseRemote(url)
		}
		if err != nil {
			fprintf(env.Stderr, "vcs: no home remote. Pass --host. %v\n", err)
			return ExitFail
		}
	}
	// --user belongs to login alone, as it did in vcs-session.sh.
	if o.flags["user"] != "" && v.Name != "login" {
		return usage(env, v)
	}
	base := baseURL(env, host)
	switch v.Name {
	case "login":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
		user := o.flags["user"]
		if user == "" {
			user = firstEnv(env, "VCS_USER", "FORGEJO_USER")
		}
		pass := firstEnv(env, "VCS_PASSWORD", "FORGEJO_PASSWORD")
		// The password of the environment names no server, as a token there does not.
		if pass != "" && env.Auth != nil && !env.Auth.System.Chosen(ctx, host, "") {
			fprintf(env.Stderr, "vcs: VCS_PASSWORD is set, but vcs does not send it to %s, a server that you did not choose. To allow it, set VCS_HOST=%s\n", host, host)
			pass = ""
		}
		// A vault that does not open cannot keep the session. Say so before the password.
		if _, err := env.vault().Names(); errors.Is(err, vault.ErrLocked) {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		// With no new account and no new password, a good session is enough.
		if o.flags["user"] == "" && pass == "" {
			if name, val, err := session.Load(env.vault(), host); err == nil && session.Check(ctx, base, name, val) == nil {
				fprintf(env.Stderr, "Already signed in to %s. For another account, pass --user.\n", host)
				break
			}
		}
		if user == "" || pass == "" {
			if !env.IsTerminal || env.ReadPassword == nil {
				fprintln(env.Stderr, "vcs: give --user, and set VCS_PASSWORD")
				return usage(env, v)
			}
			var ok bool
			if user, pass, ok = promptLogin(ctx, env, host, user, pass); !ok {
				return ExitFail
			}
		}
		name, val, err := session.Login(ctx, base, user, pass)
		if errors.Is(err, session.ErrSecondFactor) && env.IsTerminal && env.ReadPassword != nil {
			fprintf(env.Stderr, "%s needs a second factor, so take the session from your browser.\n", host)
			fprintf(env.Stderr, "Sign in there, open the developer tools, and copy the value of the cookie `%s`.\n", session.Candidates[0])
			return keepCookie(ctx, env, v, base, host, pasteCookie(env))
		}
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		if err := saveSession(env, host, name, val); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		saidSession(env, host, user)
	case "import":
		if env.IsTerminal && env.ReadPassword != nil {
			return keepCookie(ctx, env, v, base, host, pasteCookie(env))
		}
		data, err := io.ReadAll(io.LimitReader(env.Stdin, 4096))
		if err != nil {
			return usage(env, v)
		}
		return keepCookie(ctx, env, v, base, host, string(data))
	case "status":
		name, val, err := session.Load(env.vault(), host)
		if err == nil {
			err = session.Check(ctx, base, name, val)
		}
		if err != nil {
			fprintf(env.Stderr, "vcs: no good session for %s. %v\n", host, err)
		}
		if at := session.SavedAt(env.vault(), host); !at.IsZero() {
			fprintf(env.Stderr, "The session was saved %s.\n", at.Local().Format("2006-01-02 15:04 MST"))
		}
		if err != nil {
			return ExitNoSession
		}
	case "logout":
		if err := session.Remove(env.vault(), host); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
	}
	fprintln(env.Stdout, "ok")
	return ExitOK
}

// saveSession keeps a session in the vault. A session file of the host means that an earlier
// vcs signs in on this machine too. The save deletes that file, so say what that does.
func saveSession(env Env, host, name, value string) error {
	v := env.vault()
	old := v.OldFile(vault.SessionEntry(host))
	if err := session.Save(v, host, name, value); err != nil {
		return err
	}
	if old != "" {
		fprintf(env.Stderr, "Moved %s into the vault. vcs 0.0.16 and earlier cannot read the vault. Update each project that pins one of them.\n", old)
	}
	return nil
}

// pasteCookie reads a cookie value at a hidden prompt.
func pasteCookie(env Env) string {
	fprint(env.Stderr, "Paste the cookie value: ")
	val, err := env.ReadPassword()
	fprintln(env.Stderr)
	if err != nil {
		return ""
	}
	return val
}

// keepCookie tests the cookie of a browser and keeps it. input is the value alone, or
// name=value. A bare value goes under each known name.
func keepCookie(ctx context.Context, env Env, v Verb, base, host, input string) int {
	val := strings.Join(strings.Fields(input), "")
	if val == "" {
		return usage(env, v)
	}
	name := ""
	if n, rest, ok := strings.Cut(val, "="); ok && n != "" && !strings.Contains(n, ";") {
		name, val = n, rest
	}
	var err error
	if name == "" {
		name, err = session.CheckAny(ctx, base, val)
	} else {
		err = session.Check(ctx, base, name, val)
	}
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	if err := saveSession(env, host, name, val); err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	saidSession(env, host, "")
	fprintln(env.Stdout, "ok")
	return ExitOK
}

// tokenUser asks the server who owns the token that vcs stored for this host, so that a login
// can offer the name. It sends only a token of the vcs store, and only to its own host.
func tokenUser(ctx context.Context, env Env, host string) string {
	if env.Auth == nil || env.RemoteURL == nil {
		return ""
	}
	url, err := env.RemoteURL()
	if err != nil {
		return ""
	}
	home, repo, err := forge.ParseRemote(url)
	if err != nil || home != host {
		return ""
	}
	kind, err := env.Auth.Kind(host)
	if err != nil {
		return ""
	}
	found, ok := env.Auth.System.Current(ctx, kind, host, repo)
	if !ok || (found.Source != auth.SourceStore && found.Source != auth.SourceRepo && found.Source != auth.SourceOwner) {
		return ""
	}
	r, err := authProbe(ctx, authForge{host: host, repo: repo, kind: kind}, found.Token, env)
	if err != nil {
		return ""
	}
	return r.User
}

// firstEnv returns the first of the named variables that holds a value. The names of vcs come
// first, and the names that the scripts of agent-standards read come after.
func firstEnv(env Env, names ...string) string {
	for _, n := range names {
		if v := env.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func artifactCols(a forge.Artifact) []string {
	note := ""
	if a.Expired {
		note = "expired"
	}
	return []string{strconv.FormatInt(a.ID, 10), a.Name, strconv.FormatInt(a.Size, 10), note}
}

// artifactGet writes each wanted artifact as the zip the server sent. It writes no other file.
func artifactGet(ctx context.Context, c forge.Client, env Env, o opts, runIndex int64) int {
	id, err := resolveRun(ctx, c, runIndex)
	if err != nil {
		return fail(env, err)
	}
	arts, err := c.CIArtifacts(ctx, id)
	if err != nil {
		return fail(env, err)
	}
	all := o.flags["all"] == "true"
	var want []forge.Artifact
	if all {
		for _, a := range arts {
			if !a.Expired {
				want = append(want, a)
			}
		}
		if len(want) == 0 {
			fprintf(env.Stderr, "vcs: run %d has no artifact that can be downloaded\n", id)
			return ExitFail
		}
	} else {
		name := o.pos[1]
		for _, a := range arts {
			if a.Name == name {
				want = append(want, a)
			}
		}
		if len(want) == 0 {
			names := make([]string, 0, len(arts))
			for _, a := range arts {
				names = append(names, a.Name)
			}
			fprintf(env.Stderr, "vcs: run %d has no artifact named %q. It has: %s\n", id, name, strings.Join(names, ", "))
			return ExitFail
		}
		if want[0].Expired {
			fprintf(env.Stderr, "vcs: artifact %q expired and the server removed it\n", name)
			return ExitFail
		}
	}
	// The server gives each name, and the name becomes a path. Check all names before the
	// first write.
	for _, a := range want {
		if !safeAssetName(a.Name) {
			fprintf(env.Stderr, "vcs: the artifact name %q is not a plain file name, so nothing is written\n", a.Name)
			return ExitFail
		}
	}
	if o.flags["unzip"] == "true" {
		return artifactUnzip(ctx, c, env, o, want, all)
	}
	for _, a := range want {
		path, overwrite := a.Name+".zip", false
		switch out := o.flags["o"]; {
		case all && out != "":
			path = filepath.Join(out, path)
		case !all && out != "":
			path, overwrite = out, true
		}
		flag := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if overwrite {
			flag = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		f, err := os.OpenFile(path, flag, 0o644)
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		n, err := c.CIArtifactGet(ctx, a, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(path) // never leave a half file
			return fail(env, err)
		}
		row(env, path, strconv.FormatInt(n, 10))
	}
	return ExitOK
}

// artifactUnzip downloads each artifact to a temporary zip and unpacks it into a new folder.
// The folder is <name> in the current directory. With -o it is <dir>/<name> for --all, and the
// path itself for one artifact. A folder that exists stops the command.
func artifactUnzip(ctx context.Context, c forge.Client, env Env, o opts, want []forge.Artifact, all bool) int {
	for _, a := range want {
		dir := a.Name
		switch out := o.flags["o"]; {
		case all && out != "":
			dir = filepath.Join(out, a.Name)
		case !all && out != "":
			dir = out
		}
		if _, err := os.Lstat(dir); err == nil {
			fprintf(env.Stderr, "vcs: %s exists. Give a new folder with -o\n", dir)
			return ExitFail
		}
		tmp, err := os.CreateTemp(filepath.Dir(filepath.Clean(dir)), ".vcs-artifact-*.zip")
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		n, err := c.CIArtifactGet(ctx, a, tmp)
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = unzipNew(tmp.Name(), dir)
		}
		_ = os.Remove(tmp.Name())
		if err != nil {
			return fail(env, err)
		}
		row(env, dir, strconv.FormatInt(n, 10))
	}
	return ExitOK
}

// readText reads a body from a file, or from standard input for "-". An empty text is an error.
func readText(env Env, name string) (string, error) {
	var raw []byte
	var err error
	if name == "-" {
		raw, err = io.ReadAll(env.Stdin)
	} else {
		raw, err = os.ReadFile(name)
	}
	if err == nil && strings.TrimSpace(string(raw)) == "" {
		err = errors.New("empty")
	}
	return string(raw), err
}

func isNum(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

// listFilter builds the filter of a list verb from its flags. --label takes names separated
// by commas, and an item must carry every one.
func listFilter(o opts, limit int) forge.ListFilter {
	f := forge.ListFilter{State: o.flags["state"], Milestone: o.flags["milestone"], Query: o.flags["query"], Limit: limit}
	for _, l := range strings.Split(o.flags["label"], ",") {
		if l = strings.TrimSpace(l); l != "" {
			f.Labels = append(f.Labels, l)
		}
	}
	return f
}

// ciFailed prints one row for each red job of a pull request head or a commit: run id, job id,
// job name, and the first error line of the log. It checks that each run belongs to the commit.
func ciFailed(ctx context.Context, c forge.Client, env Env, target string) int {
	sha := target
	if len(target) <= 6 {
		n, _ := strconv.Atoi(target)
		s, err := c.PRStatus(ctx, n)
		if err != nil {
			return fail(env, err)
		}
		sha = s.HeadSHA
	}
	runs, err := c.CIRuns(ctx, forge.RunFilter{SHA: sha, Limit: 0})
	if err != nil {
		return fail(env, err)
	}
	for _, r := range runs {
		if !strings.HasPrefix(r.SHA, strings.ToLower(sha)) && !strings.HasPrefix(strings.ToLower(sha), strings.ToLower(r.SHA)) {
			fprintf(env.Stderr, "vcs: run %d belongs to commit %s, not %s\n", r.ID, r.SHA, sha)
			return ExitFail
		}
		if r.Status != "failure" && r.Status != "error" {
			continue
		}
		jobs, err := c.CIJobs(ctx, r.ID)
		if err != nil {
			return fail(env, err)
		}
		for _, j := range jobs {
			if j.Status != "failure" && j.Status != "error" {
				continue
			}
			first := ""
			if !j.NoLog {
				log, err := c.CILog(ctx, j.ID)
				switch {
				case err != nil:
					first = "(log unreadable)"
				default:
					first = firstError(log)
				}
			}
			row(env, strconv.FormatInt(r.ID, 10), strconv.FormatInt(j.ID, 10), j.Name, first)
		}
	}
	return ExitOK
}

// firstError returns the text of the first ::error:: line of a log.
func firstError(log string) string {
	for _, line := range strings.Split(log, "\n") {
		if i := strings.Index(line, "::error"); i >= 0 {
			rest := line[i:]
			if j := strings.Index(rest, "::"); j >= 0 {
				if k := strings.Index(rest[j+2:], "::"); k >= 0 {
					return strings.TrimSpace(rest[j+2+k+2:])
				}
			}
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// prStatuses prints the status rows of one commit, newest first: context, state, address. With
// --latest it keeps the newest row of each context, sorted by context. With --description it adds
// the description as a last column.
func prStatuses(ctx context.Context, c forge.Client, env Env, o opts) int {
	l, ok := c.(forge.StatusLister)
	if !ok {
		fprintln(env.Stderr, "vcs: this host has no pr statuses yet")
		return ExitUnavailable
	}
	rows, err := l.CommitStatuses(ctx, o.pos[0])
	if err != nil {
		return fail(env, err)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	if o.flags["latest"] == "true" {
		seen := map[string]bool{}
		kept := rows[:0:0]
		for _, r := range rows {
			if !seen[r.Context] {
				seen[r.Context] = true
				kept = append(kept, r)
			}
		}
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].Context < kept[j].Context })
		rows = kept
	}
	for _, r := range rows {
		cols := []string{r.Context, r.Status, r.URL}
		if o.flags["description"] == "true" {
			cols = append(cols, r.Description)
		}
		row(env, cols...)
	}
	return ExitOK
}

// promptLogin asks for what a login still lacks. It says what the login is for, offers a known
// user name, and reads the password without an echo. It never prints the password.
func promptLogin(ctx context.Context, env Env, host, user, pass string) (string, string, bool) {
	fprintf(env.Stderr, "This signs in to the Forgejo web interface of %s.\n"+
		"The token API cannot do some verbs, such as `vcs ci rerun`. They need a web session.\n"+
		"vcs keeps the session cookie, never the password.\n", host)
	if user == "" {
		def := ""
		if env.KnownUser != nil {
			def = env.KnownUser(host)
		}
		if def == "" {
			def = tokenUser(ctx, env, host)
		}
		if def != "" {
			fprintf(env.Stderr, "User name [%s]: ", def)
		} else {
			fprint(env.Stderr, "User name: ")
		}
		line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
		user = strings.TrimSpace(line)
		if user == "" {
			user = def
		}
		if user == "" {
			fprintln(env.Stderr, "vcs: no user name given")
			return "", "", false
		}
	}
	if pass == "" {
		fprintf(env.Stderr, "Password for %s: ", user)
		p, err := env.ReadPassword()
		fprintln(env.Stderr)
		if err != nil || p == "" {
			fprintln(env.Stderr, "vcs: no password given")
			return "", "", false
		}
		pass = p
	}
	return user, pass, true
}

// changeComment edits or deletes one comment. A host that keeps inline comments apart from
// thread comments gets the thread route first. When that says not found, it gets the inline
// route. With inline set, it gets the inline route only. A comment that neither route finds
// returns an error that names both routes.
func changeComment(c forge.Client, cm forge.CommentManager, inline bool,
	thread func(forge.CommentManager) error, onLine func(forge.InlineCommentManager) error) error {
	im, split := c.(forge.InlineCommentManager)
	if inline {
		if !split {
			return fmt.Errorf("this host keeps no inline comments apart: %w", forge.ErrUnsupported)
		}
		return onLine(im)
	}
	err := thread(cm)
	if err == nil || !split || !errors.Is(err, forge.ErrNotFound) {
		return err
	}
	if err2 := onLine(im); err2 != nil {
		if errors.Is(err2, forge.ErrNotFound) {
			return fmt.Errorf("no comment has this id, as a thread comment or as an inline comment: %w", forge.ErrNotFound)
		}
		return err2
	}
	return nil
}

// prFlag reads the --pr flag as a number. It returns 0 when the flag is absent or bad.
func prFlag(o opts) int {
	n, err := strconv.Atoi(o.flags["pr"])
	if err != nil || n < 1 {
		return 0
	}
	return n
}
