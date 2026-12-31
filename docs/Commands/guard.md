# The `vcs guard` command

Check one tool call of Claude Code before it runs, as a PreToolUse hook does. It reads the call as JSON on standard input. It holds the rules of vcs-guard.sh and mcp-write-guard.sh of agent-standards, and needs no jq and no perl. It runs a script of the session's own project only, which is the repository of CLAUDE_PROJECT_DIR and its worktrees. A commit in another checkout runs no script of that checkout. It does not change any settings file. A call that it can not read passes, as with the scripts.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs guard < call.json
```

## Output

Nothing for a call that passes. For a refused call, one line of JSON with a deny decision and the reason. The exit code is 0 in both cases.

## Example

The output below is an example with made-up data, not a real run.

```text
$ echo '{"tool_name":"Bash","tool_input":{"command":"git status"}}' | vcs guard
```

## Exit codes

- 0 the call passed, or the refusal is on standard output
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | none |
| ok | none |
| unavailable | none |
| usage | give no argument, and send the call on standard input |
