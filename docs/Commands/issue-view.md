# The `vcs issue view` command

Print one issue with its body and its comments.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs issue view <n> [--json]
```

## Output

A first row, tab-separated: number, title, state, labels, milestone, global id, web address. The id and the address stay empty when the driver has none. Then a blank line and the body. Then each comment: a blank line, a row of `comment`, the writer, and the date, and the text.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs issue view 14
14	Fix the retry	open	bug	v1.2

The client gives up after one failed call.

comment	maria	2026-11-20
I can reproduce this.
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 printed the issue
- 1 the call failed or the issue is not found
- 64 usage error
- 69 no usable driver, or the driver has no issue view

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the number with vcs issue list |
| ok | to work on it, run vcs git branch create <type/short-name> |
| unavailable | stop and ask the user. This host has no issue view yet |
| usage | run vcs issue view <n> with the number of one issue |
