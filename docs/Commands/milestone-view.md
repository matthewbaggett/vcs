# The `vcs milestone view` command

Show one milestone. Give the id or the title. A closed milestone counts too.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs milestone view <id|title> [--json]
```

## Output

One row: id, title, state, open issues, closed issues, due date, description. The description fits on one line, and each newline shows as the two characters \n.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs milestone view v1.2
3	v1.2	open	4	11	2026-12-01	The retry release.
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 shown
- 1 the call failed or the milestone is not found
- 64 usage error
- 69 no usable driver, or the driver has no milestone support

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs milestone list --state all to see the titles |
| ok | none |
| unavailable | stop and ask the user. This host has no milestone support yet |
| usage | give an id or a one-line title |
