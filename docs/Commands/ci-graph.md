# The `vcs ci graph` command

Draw the jobs of one CI run as a tree on a time axis. Each job is under the job that it waited for last. The drawing leaves out the other needs of a job. The longest chain of jobs shows why the run took its time. With no run id, it draws the newest run of each workflow on the head of the current branch.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs ci graph [<run-id|run-address> | --branch <name|#n>] [--draw]
```

## Output

At a terminal a person gets a drawing: state, name, time, and a bar for each job. NO_COLOR turns the colour off. Pipes and agents get one tab-separated row for each job, with no header: job-id, name, status, start, duration, needs, run-id. The start counts seconds from the start of the run. Needs holds job ids with commas. An unknown start or duration is empty.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs ci graph 331 --draw
ci.yml  run 331  #12  Add the retry
✗ failure  wall 3m00s  3 jobs, 1 skipped

JOB            TIME  0         1m        2m        3m
✓ changes       30s  █████
├─✓ lint        45s       ▒▒▒▒▒▒▒
└─✗ test      2m30s       █████████████████████████

⊘ skipped: publish
✗ test: vcs ci log 902 --tail 80
█ longest chain   ▒ other jobs   · waiting
```

## Flags

| Flag | Meaning |
|---|---|
| `--branch <name|#n>` | Draw the head of this branch, or of pull request `#<n>`. For a branch it takes the commit that origin holds. Give no run id with it. |
| `--draw` | Draw the graph for a pipe or an agent, at COLUMNS or 100 columns and with no colour. |

## Exit codes

- 0 printed the graph
- 1 the call failed, the run is not found, or the branch has no run
- 64 usage error
- 69 no usable driver, or the forge cannot draw a run

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | get the run-id again with vcs ci runs |
| ok | for a failed job, run vcs ci log <job-id> --tail 80 |
| unavailable | use vcs ci jobs, which lists the jobs |
| usage | give a run-id, the web address of a run, or --branch |
