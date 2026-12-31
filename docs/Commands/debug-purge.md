# The `vcs debug purge` command

Remove the debug log, or only the records before a time. A removal of the whole file needs no key.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs debug purge [--before <time>]
```

## Output

One line: `ok`, or `removed <n>` with --before.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs debug purge --before 2026-01-01
removed 12
```

## Flags

| Flag | Meaning |
|---|---|
| `--before <time>` | Remove the records before this time: a date, a full time such as 2026-01-02T03:04:05Z, or an age such as 24h. |

## Exit codes

- 0 removed, or there was nothing
- 1 the removal failed
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed. vcs debug purge with no flag removes the whole file |
| ok | none |
| unavailable | none |
| usage | run vcs help debug purge |
