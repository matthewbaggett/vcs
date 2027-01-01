# The `vcs time total` command

Add up the time entries of one issue, or of the whole repository with no number.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs time total [<n>] [--mine] [--json]
```

## Output

One row: seconds, then the total as 1h25m0s.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | no |

A forge with `no` exits 69.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs time total 14
5400	1h30m0s
```

## Flags

| Flag | Meaning |
|---|---|
| `--mine` | Only the entries of the caller. |
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 printed
- 1 the call failed
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the number and the token |
| ok | none |
| unavailable | stop and ask the user. This host has no time tracking yet |
| usage | give no number, or one issue number |
