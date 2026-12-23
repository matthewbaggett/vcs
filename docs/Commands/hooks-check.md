# The `vcs hooks check` command

Report an installed git hook that is missing or stale. It asks hk which of pre-commit, commit-msg, and pre-push hk.pkl declares. Then it reads the hooks that git would run. These come from the hooks directory or the git configuration. It writes nothing and installs nothing. A project with no hk.pkl has no hook to install.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs hooks check [<dir>] [--json]
```

## Output

One row for each stage: the stage, `ok`, `missing`, or `stale`, and the reason. With --json, a list holds the same data.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs hooks check
pre-commit	ok	
pre-push	missing	hk.pkl declares the stage, and git has no hook for it
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print the result as JSON. |

## Exit codes

- 0 each declared stage has its hook
- 1 a hook is missing or stale
- 64 usage error
- 69 hk did not read hk.pkl

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run hk install, then run vcs hooks check again |
| ok | none |
| unavailable | run mise install, then run vcs hooks check again |
| usage | give at most one directory |
