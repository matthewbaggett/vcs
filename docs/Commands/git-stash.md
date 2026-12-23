# The `vcs git stash` command

Set work aside and bring it back. push needs a message, and -u also stashes untracked files. show prints the patch of one stash, stash@{0} by default. apply, drop, and the verb that applies and drops take one stash named as stash@{n}. vcs refuses a bare stash, a sha, or a branch name. drop and that verb print the message, branch, and sha of the stash first, and then act, so the line stays in the output as a record. Git keeps no copy of a dropped stash, and the printed sha is how to get it back. There is no clear: vcs never drops every stash at once.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs git [-C <dir>] stash push -m <message> [-u] | list | show [stash@{n}] | apply|drop|pop stash@{n}
```

## Output

The whole output of the git command. drop and that verb first print one line: the ref, the message, and the sha.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs git stash drop stash@{1}
vcs: stash stash@{1}: On fix/retry: old idea (sha 2e9a41c0b7d35f1a8c6e4b2d90a7f3c15e8b6d42)
vcs: this drops the stash. Recover it from the sha above with: git stash store -m <message> <sha>
Dropped stash@{1} (2e9a41c0b7d35f1a8c6e4b2d90a7f3c15e8b6d42)
```

## Exit codes

- 0 done
- 1 a check or git failed, or no stash has that name
- 64 usage error, or a refused verb or flag
- 65 the message has an AI credit line
- 69 this build cannot run git

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs git stash list, then use the stash@{n} name it prints |
| lint | delete the credit line from the message, then run the command again |
| ok | none |
| unavailable | stop and ask the user. This build cannot run git |
| usage | use push -m <message> [-u], list, show [stash@{n}], apply stash@{n}, drop stash@{n}, or pop stash@{n} |
