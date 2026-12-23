# The `vcs git pull` command

Fetch the current branch from origin and move it forward, main included. It never makes a merge commit. A branch with a commit that origin lacks stays where it is, and the command lists those commits.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs git [-C <dir>] pull
```

## Output

The output of git fetch and git merge --ff-only, or one line when the branch is already at the tip.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs git pull
Updating 1a2b3c4..5d6e7f8
Fast-forward
```

## Exit codes

- 0 moved, or already at the tip
- 1 the branch holds a commit that origin lacks, the checkout has no branch, or git failed
- 64 usage error
- 69 this build cannot run git

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the reason that vcs printed. To take main into a work branch, run vcs git merge origin/main |
| ok | none |
| unavailable | stop and ask the user. This build cannot run git |
| usage | give no argument. The command moves the current branch |
