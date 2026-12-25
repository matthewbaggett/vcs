# The `vcs pr tick` command

Read every open pull request once. Report each one that needs a person, and each one that is ready: not a draft, merges clean, targets main, and has green checks. With --merge, merge the ready ones. Use --merge only when the owner has said to merge ready pull requests.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr tick [--merge]
```

## Output

One row for each pull request that needs attention: a word, the number, the head sha. The words: `MERGED`, `MERGED-BUT-NOT-LANDED`, `MERGE-FAILED`, `RED`, `NOT-MERGEABLE` (with ci=<state>), `DRAFT-GREEN`, `DRAFT-RED`, and `WOULD-MERGE`. With nothing to report, it prints `QUIET`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr tick
WOULD-MERGE	12	5888000a1bc3
DRAFT-RED	13	29a8b0f4c2d1
```

## Flags

| Flag | Meaning |
|---|---|
| `--merge` | Merge each pull request that is ready. Without it, the command prints `WOULD-MERGE` and merges nothing. |
| `--dry-run` | Changes nothing, because the command merges nothing by default. It stays for old calls. It can not go with --merge. |

## Exit codes

- 0 the pass ran. The rows hold the result
- 1 the call to list the pull requests failed
- 64 usage error
- 69 no usable driver, or the driver has no pr list, or no pr merge with --merge

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run the command again. If it fails twice, stop and report the error |
| ok | act on each row: fix a `RED` or `NOT-MERGEABLE` pull request, mark a `DRAFT-GREEN` one ready, and check a `MERGE-FAILED` one with vcs pr status <n> |
| unavailable | stop and ask the user. This host has no pr list or pr merge yet |
| usage | run vcs pr tick with no argument. Add --merge only when the owner has said to merge |
