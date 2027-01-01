# The `vcs ci jobs` command

List the jobs of one CI run.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs ci jobs <run-id|run-address> [--graph|--no-graph] [--json]
```

## Output

At a terminal a person gets the job graph in place of the job rows. It shows the state and time of each job. A line runs to each job that waits on it. Pipes and agents get rows. One row for each job, tab-separated: job-id, name, status, attempt, note. The note is `no-log` on a wrapper job. When the run made artifacts, one row follows for each artifact: `artifact`, artifact-id, name, uncompressed size in bytes, note. The note is `expired` for an artifact that the server removed. The server ties an artifact to the run, not to a job, so these rows come after all the job rows.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

Forgejo 15 has no job list, and the verb exits 69 there.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs ci jobs 331
902	gate	failure	1	
903	publish	skipped	1	no-log
artifact	77	coverage	20480	
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |
| `--graph` | Draw the job graph, even when the output is not a terminal. |
| `--no-graph` | Keep the plain rows, with no graph. |

## Exit codes

- 0 printed the rows
- 1 the call failed or the run is not found
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | get the run-id again with vcs ci runs |
| ok | for a failed job, run vcs ci log <job-id> --tail 80. For an artifact row, run vcs ci artifact get <run-id> <name> |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give a run-id or the web address of a run |
