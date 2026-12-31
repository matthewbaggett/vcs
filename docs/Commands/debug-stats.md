# The `vcs debug stats` command

Show the size and the age of the debug log, and the count of each kind of record.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs debug stats
```

## Output

One row for each fact, as name and value: file, bytes, frames, oldest, newest, then each kind. A cut row follows when a crash left a part of a frame.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs debug stats
file	/home/me/.config/vcs/debug.vcslog
bytes	40960
frames	31
oldest	2026-01-02T03:04:05Z
newest	2026-01-03T10:00:00Z
command	31
request	58
event	0
news	0
forecast	0
fault	1
```

## Exit codes

- 0 printed
- 1 the log did not open
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed |
| ok | none |
| unavailable | none |
| usage | run vcs debug stats with no argument |
