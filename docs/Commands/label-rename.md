# The `vcs label rename` command

Change the name of one label. Find the id with vcs label list.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs label rename <id> <name>
```

## Output

One row: `renamed`, the id, and the new name.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs label rename 2 documentation
renamed	2	documentation
```

## Exit codes

- 0 renamed
- 1 the call failed or the label is not found
- 64 usage error
- 69 no usable driver, or the driver has no label support

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | get the id again with vcs label list |
| ok | run vcs label list to check the name |
| unavailable | stop and ask the user. This host has no label support yet |
| usage | give a numeric id and a one-line name |
