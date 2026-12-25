# The `vcs release upload` command

Upload files to a release. A file name that the release has already stops the command before any upload, unless you pass --replace. Each file must be a plain file, not a link, and not empty.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release upload <tag> <file>... [--replace]
```

## Output

One row for each file: uploaded or replaced, name, address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release upload v1.2.0 tool.tgz --replace
replaced	tool.tgz	https://git.example/o/r/releases/download/v1.2.0/tool.tgz
```

## Flags

| Flag | Meaning |
|---|---|
| `--replace` | Remove the old file of the same name, then upload the new one. |

## Exit codes

- 0 uploaded
- 1 a call failed, no release has the tag, or the release has a file of the name
- 64 usage error, or a bad file
- 69 no usable driver, or the driver has no release verbs

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the message. After a failed replace, run the same command again |
| ok | check it with vcs release view <tag> |
| unavailable | stop and ask the user. This host has no release verbs yet |
| usage | give a tag and plain files with plain names |
