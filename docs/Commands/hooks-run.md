# The `vcs hooks run` command

Run one stage of hk.pkl with hk, on what changed. A commit stage takes the staged files. A push stage takes the commits since the upstream. After a merge of the default branch, it takes only what the branch itself changes. It runs the check of each step, never the fix. It never calls git with a write. With no hk.pkl, it runs the common set of vcs, which .vcs.toml switches.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs hooks run <stage> [<message-file>] [--all] [--json]
```

## Output

On standard error, one line for each step: `vcs: check <stage>/<step>:` then `ok`, `skipped`, `failed`, or `not run`. A step that did not pass shows its own output. A last line counts the steps and names the scope. With --json, one object on standard output holds the same data.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs hooks run pre-commit
vcs: check pre-commit/shellcheck: ok
vcs: pre-commit: 1 ok, 0 failed, 0 skipped, 0 not run. Scope: staged files
```

## Flags

| Flag | Meaning |
|---|---|
| `--all` | Run on the whole tree. |
| `--json` | Print the result as JSON too. |

## Exit codes

- 0 each step passed or skipped
- 64 usage error. Only commit-msg takes a message file, and it needs one
- 65 a step failed
- 69 a step could not run: hk, a tool, a container, or the stage is missing

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the message that vcs printed, then run vcs hooks run again |
| lint | fix what each failed step printed, then run vcs hooks run again |
| ok | none |
| unavailable | run the command that a fix line names, then run vcs hooks run again. A step that did not run is not a pass |
| usage | give one stage, such as pre-commit. Add the message file for commit-msg |
