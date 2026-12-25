# The `vcs stopwatch stop` command

Stop a timer and keep the time. Forgejo and Gitea log it as a time entry on the issue. GitHub holds no time entries, so vcs keeps a record on this machine only, in timers.json in the vcs config directory. It posts nothing to the issue, so others cannot see that time. Read the records with vcs stopwatch records.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs stopwatch stop <n>
```

## Output

One row: `stopped`, the number, and `forge` or `local`, which says where the time went. For a timer of this machine, two more columns hold the duration in seconds and as 1h25m0s. A local duration is one second or more.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

On a forge with no timer, `vcs` keeps the timer on this machine.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs stopwatch stop 14
stopped	14	forge
```

## Exit codes

- 0 stopped
- 1 the call failed, or no timer runs on the issue
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs stopwatch list to see if the timer still runs |
| ok | do not log the same time again with vcs time add |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give the number of one issue or pull request |
