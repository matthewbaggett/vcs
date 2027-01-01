# The `vcs stopwatch list` command

List the running stopwatches of the caller, and the timers that vcs keeps on this machine.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs stopwatch list [--check] [--json]
```

## Output

One row for each stopwatch: repository, issue, seconds, created. A timer of this machine has a fifth column, `local:` and its host. Only this machine shows it.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

On a forge with no timer, `vcs` keeps the timer on this machine.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs stopwatch list
acme/app	14	1260	2026-11-23T09:12:00Z
```

## Flags

| Flag | Meaning |
|---|---|
| `--check` | Exit 2 when a stopwatch runs. It means found, not failed. |
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 listed, or none runs
- 1 the call failed
- 2 with --check, a stopwatch runs
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the token and the host |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | this verb takes no number |
