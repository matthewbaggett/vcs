# The `vcs stopwatch start` command

Start a timer on an issue or a pull request. Forgejo and Gitea run the timer on the server. GitHub has no timer, so vcs keeps it on this machine only, in timers.json in the vcs config directory. Others cannot see that timer. A second start on the same issue fails. On Forgejo and Gitea, one user has one timer on the server. A start on another issue stops the timer that runs, and the server logs its time on that issue. vcs does not report that stop. A timer on this machine does not stop when you start a timer on another issue.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs stopwatch start <n>
```

## Output

One row: `started`, the number, and `forge` or `local`, which says where the timer runs.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

On a forge with no timer, `vcs` keeps the timer on this machine.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs stopwatch start 14
started	14	forge
```

## Exit codes

- 0 started
- 1 the call failed, or a timer already runs on the issue
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs stopwatch list to see if the timer already runs |
| ok | run vcs stopwatch stop with the same number when the work ends |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give the number of one issue or pull request |
