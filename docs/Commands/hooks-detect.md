# The `vcs hooks detect` command

List the tools and the tasks that mise.toml declares, and say where each tool is. It reads .mise.toml when there is no mise.toml. It never installs a tool and never calls the forge. For now it skips hk.pkl and the git hooks.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs hooks detect [<dir>] [--json]
```

## Output

One row for each tool: `tool`, name, version, and `path`, `mise`, or `missing`. One row for each task: `task`, name, command. With --json, an object with file, tools, and tasks.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs hooks detect
tool	hk	2.13.0	mise
task	hooks	hk install
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print the list as JSON. |

## Exit codes

- 0 listed, or the project has no mise file
- 1 the mise file has an error
- 64 usage error
- 69 a pinned tool is missing

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | repair the mise file that vcs named, then run vcs hooks detect again |
| ok | none |
| unavailable | run mise install, then run vcs hooks detect again |
| usage | give at most one directory |
