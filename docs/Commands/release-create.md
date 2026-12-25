# The `vcs release create` command

Make one release, and upload its files. With files, the release stays a draft until the last upload ends. The host makes the tag when it does not exist. The command lints the title and the text.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release create <tag> [<file>...] [--title <text>] [--body <text> | --body-file <path>] [--target <ref>] [--draft] [--prerelease] [--no-trace]
```

## Output

One row for each file: uploaded, name, address. Then one row: created, tag, address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release create v1.2.0 --body-file notes.md tool.tgz
uploaded	tool.tgz	https://git.example/o/r/releases/download/v1.2.0/tool.tgz
created	v1.2.0	https://git.example/o/r/releases/tag/v1.2.0
```

## Flags

| Flag | Meaning |
|---|---|
| `--title <text>` | The title. The default is the tag. |
| `--body <text>` | The text of the release. |
| `--body-file <path>` | Read the text from a file, or from standard input for -. |
| `--target <ref>` | The branch or commit of a new tag. The default is the default branch. |
| `--draft` | Leave the release as a draft. |
| `--prerelease` | Mark the release as a prerelease. |
| `--no-trace` | Send the text with no hidden trace line. |

## Exit codes

- 0 created
- 1 a call failed, or a release of the tag exists. After a failed upload the release stays a draft
- 64 usage error, a bad tag, or a bad file
- 65 a guard rule or the prose lint refuses the text, and the command sends nothing
- 69 no usable driver, or the driver has no release verbs

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the message, then run vcs release view <tag> |
| lint | fix each finding that vcs printed, then run the command again |
| ok | check it with vcs release view <tag> |
| unavailable | stop and ask the user. This host has no release verbs yet |
| usage | give a tag, and plain files with plain names |
