# The `vcs stopwatch records` command

List the stopped timers that vcs keeps on this machine, with their times, for every host. It calls no forge and needs no remote. A time that a forge holds is not in this list. Read it with vcs time list.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs stopwatch records [--json]
```

## Output

One row for each record, oldest stop first: repository, issue, seconds, the duration as 1h25m0s, started, stopped, and `local:` and its host.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

On a forge with no timer, `vcs` keeps the timer on this machine.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs stopwatch records
acme/app	14	1260	0h21m0s	2026-11-23T09:12:00Z	2026-11-23T09:33:00Z	local:github.com
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 listed, or no record
- 1 vcs cannot read the file
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the error, which names the file |
| ok | none |
| unavailable | stop and ask the user |
| usage | this verb takes no number |
