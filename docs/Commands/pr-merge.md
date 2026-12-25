# The `vcs pr merge` command

Merge a pull request. Run it only when the owner has said to merge that pull request. The command does not check the checks, so run vcs pr status first. It works on Forgejo, Gitea, and GitHub.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr merge <n> [--method merge|rebase|rebase-merge|squash] [--delete-branch]
```

## Output

One line: `merged` and the number. If the head branch stays after the merge, a note on standard error says why.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr merge 13 --method squash
merged 13
```

## Flags

| Flag | Meaning |
|---|---|
| `--method` | How to merge. The default is merge. GitHub takes merge, rebase, and squash only. |
| `--delete-branch` | Delete the head branch after the merge. On GitHub, the branch of a fork stays. |

## Exit codes

- 0 merged
- 1 the call failed, the server refused the merge, or the pull request already merged
- 64 usage error
- 69 no usable driver, or the driver has no pr merge

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the message. Check the merge state with vcs pr status <n> |
| lint | the command sends no text, so this exit does not occur. Check the arguments |
| ok | run vcs pr status <n> to confirm the state says merged, then vcs issue list --state open for the next one |
| unavailable | stop and ask the user. This host has no pr merge yet |
| usage | give the pull request number. The method is merge, rebase, rebase-merge or squash |
