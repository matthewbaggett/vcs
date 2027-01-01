# The `vcs pr list` command

List pull requests, newest first.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr list [--state open|closed|all] [--label <name,name>] [--milestone <title>] [--ci] [--limit <n>] [--json]
```

## Output

One row for each pull request, tab-separated: number, title, head branch, base branch, mergeable, ci, labels, milestone. The ci column is empty unless you pass --ci. Labels are comma-separated.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr list --state open --ci
12	Add the retry	fix/retry	main	true	success	bug	v1.2
15	Docs for the board	docs/board	main	true	pending		
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |
| `--state` | Keep open, closed, or all pull requests. The default is open. |
| `--label` | Keep the pull requests that carry every label. Separate names with commas. |
| `--milestone` | Keep the pull requests of one milestone. |
| `--ci` | Fill the ci column. It costs one more request for each pull request. |
| `--limit` | Keep the newest <n> rows after the filter. The default keeps all. |

## Exit codes

- 0 printed the rows (an empty list is not an error)
- 1 the call failed
- 64 usage error
- 69 no usable driver, or the driver has no pr list

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run the command again. If it fails twice, stop and report the error |
| ok | take a number from the first column and run vcs pr status <n> |
| unavailable | stop and ask the user. This host has no pr list yet |
| usage | see vcs pr list for the flags |
