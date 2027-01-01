# The `vcs pr waiting` command

Show what each open pull request waits on, and from whom. A draft, a conflict, or a red check waits on the person who opened it. A running check waits on CI. A requested review names each reviewer. Requested changes wait on the person who opened it, and name the reviewer. Too few approvals for the branch rule show the count that is still missing. A comment with no reply waits on the person that it names with @, or else on the person who opened it. A pull request also waits on each one that must merge before it. With a number, show that pull request only.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr waiting [<n>] [--json]
```

## Output

One row for each wait: the number, what it waits on, who has the next move, and the title. A wait is draft, conflict, red-check, or running-check. It can also be review, changes, approval, or approval-unknown. The last ones are comment, pull-request, and nothing. With --json, one object on each line, with number, on, who, and title.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr waiting
12	review	maria	Add the store
14	pull-request	#12	Read from the store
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
| ok | do the waits that name you, then run vcs pr waiting again |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give one pull request number, or none |
