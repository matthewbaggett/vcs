# The `vcs git branch` command

Make, switch, rename, delete, or list branches. create checks the name with the type/short-description rule, and starts from origin/main unless you name a start point. rename --remote also renames the branch on the server, when the driver can. An open pull request keeps its number. delete refuses the default branch and the current one.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs git [-C <dir>] branch create|switch|rename|delete|list <args>...
```

## Output

The whole output of the git command.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs git branch create fix/retry origin/main
Switched to a new branch 'fix/retry'
```

## Exit codes

- 0 done
- 1 a check or git failed
- 64 usage error
- 69 this build cannot run git, or the driver has no branch rename

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the check or the git error that vcs printed |
| ok | after a create, change the code, then run vcs git commit |
| unavailable | stop and ask the user. This build cannot run git |
| usage | use create <name> [<start>], switch <name>, rename [<old>] <new> [--remote], delete <name> [--remote] [--force], or list |
