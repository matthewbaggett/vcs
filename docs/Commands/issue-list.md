# The `vcs issue list` command

List issues, newest first. The list holds no pull request.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs issue list [--state open|closed|all] [--label <name,name>] [--milestone <title>] [--query <text>] [--limit <n>] [--json]
```

## Output

One row for each issue, tab-separated: number, title, state, labels, milestone. Labels are comma-separated.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs issue list --state open --limit 2
14	Fix the retry	open	bug	v1.2
16	Add the board	open		
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |
| `--state` | Keep open, closed, or all issues. The default is open. |
| `--label` | Keep the issues that carry every label. Separate names with commas. |
| `--milestone` | Keep the issues of one milestone. |
| `--query` | Keep the issues whose title or body matches the text. The server filters. |
| `--limit` | Keep the newest <n> rows after the filter. The default keeps all. |

## Exit codes

- 0 printed the rows (an empty list is not an error)
- 1 the call failed
- 64 usage error
- 69 no usable driver, or the driver has no issue list

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run the command again. If it fails twice, stop and report the error |
| ok | take a number from the first column and run vcs issue view <n> |
| unavailable | stop and ask the user. This host has no issue list yet |
| usage | see vcs issue list for the flags |
