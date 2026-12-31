# The `vcs comment add` command

Post one comment on an issue or a pull request. The prose lint runs first.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs comment add <n> (--body <text> | --body-file <path>)
```

## Output

One row: the comment id and its web address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs comment add 14 --body "Fixed in the pull request."
14012 https://git.example.com/acme/app/issues/14#issuecomment-14012
```

## Flags

| Flag | Meaning |
|---|---|
| `--body` | The comment text. |
| `--body-file` | A file that holds the comment text. Use - for standard input. |
| `--trace` | Name the skill and step that sent the text, as skill or skill:step. $VCS_TRACE is the fallback. The command adds a hidden trace line to the end of the body. On github.com the line names no machine and no session. |

## Exit codes

- 0 posted
- 1 the call failed
- 64 usage error, or both or neither of the body flags
- 65 the text fails the prose lint, and the command sends nothing
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the token and the number, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give the number and one of --body or --body-file |
