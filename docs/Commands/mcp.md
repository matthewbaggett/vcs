# The `vcs mcp` command

Run a Model Context Protocol server on standard input and output. An agent app starts it in the folder of the project. Each verb is one tool, with a mark that says whether it only reads, so the app can ask a person before a write. A tool takes the arguments of the verb as a list, and runs the verb as an agent, with the same checks and lint. No network port opens. No tool signs in or takes a password, a token, or a secret. A deny rule of an agent app for shell commands does not cover these tools, so add a rule for each tool that the agent must not use. A verb that waits, such as vcs pr watch, is not a tool.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs mcp
```

## Output

One message of the protocol on each line.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ echo '{"jsonrpc":"2.0","id":1,"method":"ping"}' | vcs mcp
{"jsonrpc":"2.0","id":1,"result":{}}
```

## Exit codes

- 0 the input ended
- 1 the input or the output broke
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | none |
| ok | none |
| unavailable | none |
| usage | run vcs mcp with no argument |
