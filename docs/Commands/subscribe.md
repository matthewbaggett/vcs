# The `vcs subscribe` command

Ask for news of one item. It records the item and returns at once. Then vcs subscribe wait reads each item. The list belongs to the session in this worktree, and it ends 7 days after the last command that used it. vcs pr create and vcs git push add what they make. VCS_SESSION names a session, else the session id of Claude Code or OpenCode does.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs subscribe pr <n> | issue <n> | branch <name> | repo
```

## Output

One line: `ok`.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs subscribe issue 30
ok
```

## Exit codes

- 0 recorded, or it was there already
- 1 vcs cannot write the list
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed |
| ok | run vcs subscribe wait in the background. Its exit tells you that an item needs action |
| unavailable | none |
| usage | give pr <n>, issue <n>, branch <name>, or repo |
