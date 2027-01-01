# The `vcs pr deps` command

Show the merge order of the open pull requests. A pull request comes after another when its base is the branch of that one. The same holds for a line such as Depends on #12 in its body, and for a dependency on the forge. Two more links are guesses, with a ? after the name. One guess is that it holds the head commit of the other. The other is that both change one file. Then the higher number comes second. With a number, show that pull request, each one that must merge before it, and each one that waits for it.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr deps [<n>] [--json]
```

## Output

One row for each pull request, with each one after those it waits for: the number, the numbers that must merge first, why, and the title. The reasons have the names stacked, declared, recorded, commits?, and files?. With --json, one object on each line, with number, after, links, and title.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr deps
12			Add the store
14	12	stacked	Read from the store
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line. |

## Exit codes

- 0 done
- 1 a call failed, or no open pull request has that number
- 64 usage error
- 69 this host has no pr list

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs pr list to see the open pull requests |
| ok | merge from the top of the list down |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give one pull request number, or none |
