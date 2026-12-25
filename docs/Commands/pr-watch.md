# The `vcs pr watch` command

Poll the checks and the merge state of one pull request until both settle. It also prints a line for each CI job that changes state.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr watch <n> [--interval <seconds>] [--timeout <seconds>] [--remote <name>] [--graph|--no-graph]
       vcs pr watch <n> --status
```

## Output

A person at a terminal also gets the job graph of a run. It shows the state and time of each job. A line runs to each job that waits on it. Pipes and agents get no graph. A line for each job that changes state: time, run, job name, and state. A red job adds the vcs ci log command. One line each time the state changes: time, number, head, ci, and merge. Then a RESULT line. A failed check or a conflict adds a list before the RESULT line. With --status: watching #<n> pid=<pid>, or not watching #<n>.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr watch 12 --interval 30
2026-10-17T10:00:00Z #12 head=29a8b0f ci=pending (1/2 done, 0 failed) merge=clean
2026-10-17T10:01:00Z #12 head=29a8b0f ci=green (2/2 done, 0 failed) merge=clean
RESULT: every check passed and the pull request merges cleanly
```

## Flags

| Flag | Meaning |
|---|---|
| `--graph` | Draw the job graph, even when the output is not a terminal. |
| `--no-graph` | Keep the plain rows, with no graph. |
| `--interval` | Seconds between two polls. The default is 30. |
| `--timeout` | Seconds to wait before the command gives up. The default is 3600. |
| `--remote` | The git remote that holds the pull request refs. The default is origin. |
| `--status` | Tell whether a watcher of this pull request is alive. Exit 0 if one is, 1 if none is. |

## Exit codes

- 0 every check passed, every required check has a status, and the merge is clean
- 1 a check failed, or a read failed
- 2 the pull request conflicts with its base branch
- 3 the pull request closed or merged
- 4 the timeout came first
- 5 another watcher of this pull request is alive
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| busy | another watcher has this pull request. Wait for it to end. It gives no result here |
| closed | the pull request has landed or someone closed it. You cannot watch it or mark it ready. Run vcs pr status <n> to see which. If it landed, pull the base branch |
| conflict | merge the base branch in, push, then run vcs pr watch <n> again |
| fail | run vcs ci failed <n>, fix the cause, push, then run vcs pr watch <n> again |
| ok | the pull request is good. Hand it off, or mark it ready with vcs pr ready <n> |
| timeout | CI has not ended. Run vcs pr watch <n> again, with a longer --timeout when you need it |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | run vcs pr watch <n> with the number of one pull request |
