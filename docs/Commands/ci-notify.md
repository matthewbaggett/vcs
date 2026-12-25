# The `vcs ci notify` command

Make the issue tracker match the result of a workflow, so that a person sees a failed run that nobody watches. A failure opens an issue, or adds a comment to the one that is open. A success closes the open issue with a comment that links the run. A cancelled or skipped run does nothing. One workflow has at most one open issue, found by its label and its exact title, so do not rename it or remove the label. The command takes its token from NOTIFY_TOKEN, else GITHUB_TOKEN, and never from the store of vcs. The runner sets GITHUB_SERVER_URL, GITHUB_REPOSITORY, GITHUB_WORKFLOW, GITHUB_RUN_ID, GITHUB_RUN_NUMBER, and GITHUB_SHA. It works on Forgejo and Gitea.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs ci notify --result <success|failure|cancelled|skipped> [--summary-file <path>] [--key <name>] [--label <name>] [--repo <owner/name>]
```

## Output

One line that says what the command did: it opened, commented on, or closed an issue, or it had nothing to do.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs ci notify --result failure --summary-file sweep.log
opened #42
```

## Flags

| Flag | Meaning |
|---|---|
| `--result <value>` | The result of the job: success, failure, cancelled, or skipped. Required. |
| `--summary-file <path>` | A file to put in the issue of a failure. The command keeps the first 30000 bytes. |
| `--key <name>` | The name that tells one issue from another. The default is the workflow name. |
| `--label <name>` | The label of these issues. The default is ci-failure. The command makes it when it is not there. |

## Exit codes

- 0 the tracker matches the result, or there was nothing to do
- 1 a call failed
- 64 usage error, or no token
- 69 the host is not Forgejo or Gitea

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check that the token can write issues, then run the job again |
| ok | none |
| unavailable | stop and ask the user. This host has no driver for ci notify |
| usage | give --result, and in a workflow set NOTIFY_TOKEN |
