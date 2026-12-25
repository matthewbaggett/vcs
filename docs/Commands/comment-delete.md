# The `vcs comment delete` command

Delete one comment. Find the id with vcs comment list, or with vcs pr feedback list for an inline comment. On GitHub, an id that no thread comment has falls back to the inline comments. A deleted comment cannot come back.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs comment delete <id> [--inline] [--pr <n>]
```

## Output

One line: `ok`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs comment delete 501
ok
```

## Flags

| Flag | Meaning |
|---|---|
| `--inline` | Go straight to the inline comments. Without it, a thread comment with this id wins. |

## Exit codes

- 0 deleted
- 1 the call failed or the comment is not found
- 64 usage error
- 69 no usable driver, or the driver has no comment support

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | get the id again with vcs comment list, or with vcs pr feedback list for an inline comment |
| ok | none |
| unavailable | stop and ask the user. This host has no comment support yet |
| usage | give the numeric comment id |
