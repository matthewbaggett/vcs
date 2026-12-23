# The `vcs check attribution` command

Fail a commit or a text that credits an AI tool. It reads each commit message from the base to the head. With no refs, it reads from `origin/main` to `HEAD`. With --file, it reads one file, such as a pull request body. It never calls the forge.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs check attribution [<base> [<head>]] | --file <path>
```

## Output

One line when clean. Else `FORBIDDEN ATTRIBUTION TRAILER`, then each line with its number.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs check attribution origin/main HEAD
check-commit-attribution: no AI-attribution trailer in origin/main..HEAD.
```

## Flags

| Flag | Meaning |
|---|---|
| `--file` | Check the text of this file in place of commits. |

## Exit codes

- 0 clean
- 1 a credit line, or git or the file gave an error
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | take the credit line out of each message or text that vcs named |
| ok | none |
| unavailable | none |
| usage | give up to two refs, or --file with a path |
