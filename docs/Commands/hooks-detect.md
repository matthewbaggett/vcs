# The `vcs hooks detect` command

List the checks that a project declares. It reads the tools and tasks of mise.toml. It asks hk for the plan of pre-commit, commit-msg, and pre-push. It lists the executable hook files and scripts/vcs-checks.sh. It runs no step, installs no tool, and never calls the forge. When hk cannot read hk.pkl, it prints the names that it finds in the text.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs hooks detect [<dir>] [--json]
```

## Output

One row for each item. A tool row has `tool`, name, version, and `path`, `mise`, or `missing`. A task row has `task`, name, and command. A hook row has `hook`, stage, step, and `hk` or `scan`. A scan row can have an empty stage or step. A file row has `file` and path. With --json, one object holds the same data.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs hooks detect
tool	hk	2.13.0	mise
task	hooks	hk install
hook	pre-commit	shellcheck	hk
file	.git/hooks/pre-commit
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print the list as JSON. |

## Exit codes

- 0 listed
- 1 a project file has an error
- 64 usage error
- 69 a pinned tool is not installed, or hk did not read hk.pkl

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | repair the file that vcs named, then run vcs hooks detect again |
| ok | none |
| unavailable | run mise install, then run vcs hooks detect again. A scan row is not a check that ran |
| usage | give at most one directory |
