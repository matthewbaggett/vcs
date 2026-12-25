# The `vcs attach` command

Upload files to an issue or a pull request, and optionally post one comment that shows them.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs attach <n> <file>... [--comment] [--title <text>]
```

## Output

One row for each file: name, download address. With --comment, a last line `comment posted`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | no |

A forge with `no` exits 69.

GitHub has no public route for a file on an issue.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs attach 14 trace.png --comment
trace.png	https://forge.example/attachments/6f1c2a
comment posted
```

## Flags

| Flag | Meaning |
|---|---|
| `--comment` | Post one comment that embeds each file as an image. |
| `--title` | The first line of the comment. The default is Screenshots. |

## Exit codes

- 0 uploaded
- 1 an upload or the comment failed
- 64 usage error, or a file is not a plain file
- 65 the comment text fails the prose lint, and the command sends nothing
- 69 no usable driver, or no token (set VCS_TOKEN or FORGEJO_TOKEN_FILE, or sign in with tea)

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the token. Run the command again for the files that did not upload |
| lint | fix each finding that vcs printed in the comment text or the --title, then run the command again |
| ok | none |
| unavailable | stop and ask the user. This host has no upload route |
| usage | give the number, then one or more plain files |
