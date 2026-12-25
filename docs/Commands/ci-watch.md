# The `vcs ci watch` command

Follow every CI run of one commit, and print a line for each job that changes state. It works with no pull request. With no argument it takes the commit that you have checked out. For a branch it takes the commit that origin holds. After a push, a later vcs command also says once, on standard error, that a run turned red while nothing watched.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs ci watch [<branch|tag|commit>] [--interval <seconds>] [--timeout <seconds>] [--graph|--no-graph]
```

## Output

A person at a terminal also gets the job graph of a run. It shows the state and time of each job. A line runs to each job that waits on it. Pipes and agents get no graph. A line for each job that changes state: time, run, job name, and state. A red job adds the vcs ci log command. Then a RESULT line.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs ci watch feature/x
2026-10-17T10:00:00Z run 331 test: running
2026-10-17T10:02:00Z run 331 test: failure  (vcs ci log 902 --tail 80)
RESULT: a run did not pass
```

## Flags

| Flag | Meaning |
|---|---|
| `--graph` | Draw the job graph, even when the output is not a terminal. |
| `--no-graph` | Keep the plain rows, with no graph. |
| `--interval` | Seconds between two polls. The default is 30. |
| `--timeout` | Seconds to wait before the command gives up. The default is 3600. |

## Exit codes

- 0 every run passed
- 1 a run did not pass, the ref has no commit, or a read failed
- 4 the timeout came first, or no run started
- 64 usage error
- 69 no usable driver, or the forge cannot list jobs

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed. For a red job, run the vcs ci log command that its line gives |
| ok | none |
| timeout | CI has not ended. Run vcs ci watch again, with a longer --timeout when you need it |
| unavailable | stop and ask the user. This host cannot list jobs |
| usage | give at most one branch, tag, or commit |
