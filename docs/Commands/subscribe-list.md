# The `vcs subscribe list` command

Show the items that this session waits on.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs subscribe list [--json]
```

## Output

One row for each item: kind, then the number or the branch name. A repo item shows a dash.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs subscribe list
pr	12
issue	30
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 listed, or there is no item
- 1 vcs cannot read the list
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed |
| ok | none |
| unavailable | none |
| usage | run vcs subscribe list with no argument |
