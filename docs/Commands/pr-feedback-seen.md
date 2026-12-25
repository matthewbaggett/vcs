# The `vcs pr feedback seen` command

Record the rows of `vcs pr feedback list` that you have read, so `list --new` hides them. It reads rows on stdin and appends each new row to feedback-seen.tsv in the git common directory. Every worktree of a checkout shares that file. It adds a row only once.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr feedback seen [--repo owner/name] < rows
```

## Output

Nothing.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr feedback list --pr 14 | vcs pr feedback seen
$ vcs pr feedback list --pr 14 --new
```

## Exit codes

- 0 done
- 1 the write failed
- 64 usage error, or not in a git checkout

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the permissions of the git common directory |
| ok | none |
| unavailable | none |
| usage | run vcs help pr feedback seen |
