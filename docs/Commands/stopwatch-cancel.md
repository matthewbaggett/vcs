# The `vcs stopwatch cancel` command

Drop a timer. vcs logs no time and keeps no record.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs stopwatch cancel <n>
```

## Output

One row: `cancelled`, the number, and `forge` or `local`, which says where the timer ran.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

On a forge with no timer, `vcs` keeps the timer on this machine.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs stopwatch cancel 14
cancelled	14	forge
```

## Exit codes

- 0 cancelled
- 1 the call failed, or no timer runs on the issue
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs stopwatch list to see which timers run |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give the number of one issue or pull request |
