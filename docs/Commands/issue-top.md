# The `vcs issue top` command

Print the highest index of any issue or pull request.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs issue top [--json]
```

## Output

One number: the highest index in any state, or 0 when the repository has none.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs issue top
183
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 printed the number
- 1 the call failed
- 64 usage error
- 69 no usable driver, or the driver has no index list

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run the command again. If it fails twice, stop and report the error |
| ok | keep the number as the mark, then run vcs issue newer <mark> in the next round |
| unavailable | stop and ask the user. This host has no index list yet |
| usage | run vcs issue top with no argument |
