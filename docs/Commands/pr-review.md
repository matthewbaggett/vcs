# The `vcs pr review` command

Post one review on a pull request. A review can hold one comment on a line of the new version of a file. The prose lint runs on each text first.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr review <n> (--body <text> | --body-file <path>) [--event comment|approve|request-changes] [--path <file> --line <n> --inline-body <text>]
```

## Output

One row: the id of the review and its web address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr review 14 --body "Two notes." --path a.go --line 4 --inline-body "Rename this."
9 https://forge.example/acme/app/pulls/14#issuecomment-9
```

## Flags

| Flag | Meaning |
|---|---|
| `--body` | The text of the review. |
| `--body-file` | A file that holds the text of the review. Use - for standard input. |
| `--event` | comment, approve, or request-changes. The default is comment. |
| `--path` | The file of the inline comment. Give it with --line and --inline-body. |
| `--line` | The line of the new version of the file. |
| `--inline-body` | The text of the inline comment. |
| `--trace` | Name the skill and step that sent the text, as skill or skill:step. $VCS_TRACE is the fallback. The command adds a hidden trace line to the end of the body. On github.com the line names no machine and no session. |

## Exit codes

- 0 posted
- 1 the call failed, or the line is not in the diff
- 64 usage error, both or neither of the body flags, or a partial inline comment
- 65 a text fails the prose lint, and the command sends nothing
- 69 no usable driver, or the driver has no review support

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the number, the path, and that the line is part of the diff, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | run vcs pr feedback list --pr <n> to find the id of the inline comment |
| unavailable | stop and ask the user. This host has no review support yet |
| usage | give the number, one of --body or --body-file, and all three of --path, --line, and --inline-body or none |
