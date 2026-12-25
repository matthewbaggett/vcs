# The `vcs pr feedback list` command

List the feedback that people gave on open pull requests: thread comments, reviews, and comments on a line of the diff. Without --pr it reads each open pull request that you wrote, that names you as an assignee, or that asks you to review. It leaves out your own text.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr feedback list [--pr <n>]... [--author <login>|--all-authors] [--new] [--include-self] [--repo owner/name]
```

## Output

One row for each item, with no header. The rows are tab-separated, and oldest first within each pull request. The columns are: the pull request, the kind (comment, review, or inline), the id, the user, the time, the state, the location, the body, the thread, and resolved. The state is for a review only: approved, changes_requested, or commented. The location is for an inline comment only: path:line. The thread is the id of the review thread, and resolved is true or false. Both are for an inline comment on a host that has review threads, which is GitHub. Pass the thread to vcs thread resolve. An empty column shows -. The body sits on one line. A newline shows as the two characters \n, and a tab shows as \t.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr feedback list --pr 14
14	comment	501	maria	2026-11-24T10:00:00Z	-	-	Looks fine.\nOne nit.
14	review	9	ben	2026-11-24T12:00:00Z	changes_requested	-	Fix it.
14	inline	70	ben	2026-11-24T12:01:00Z	-	a.go:4	Rename.	-	-
```

## Flags

| Flag | Meaning |
|---|---|
| `--pr <n>` | Read this pull request. The flag can repeat. |
| `--author <login>` | Read the open pull requests of this login in place of your own. |
| `--all-authors` | Read every open pull request. |
| `--new` | Hide each row that `vcs pr feedback seen` recorded. |
| `--include-self` | Keep your own text, the claim lines, the patrol park lines, and the lines that start with feedback-fetcher:. |

## Exit codes

- 0 done. An empty list is not an error
- 1 a call to the forge failed
- 64 usage error, or not in a git checkout
- 69 this host has no feedback support

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the token, and the host and repo in the remote |
| ok | answer each row. After a fix, run vcs git push, then vcs pr watch <n> |
| unavailable | this host cannot list feedback yet |
| usage | run vcs help pr feedback list |
