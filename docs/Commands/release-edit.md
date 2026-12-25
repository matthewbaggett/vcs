# The `vcs release edit` command

Change one release. A flag that you leave out changes nothing. The command lints the new title and text.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release edit <tag> [--title <text>] [--body <text> | --body-file <path>] [--target <ref>] [--draft | --publish] [--prerelease | --stable] [--no-trace]
```

## Output

One row: edited, tag, address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release edit v1.2.0 --publish
edited	v1.2.0	https://git.example/o/r/releases/tag/v1.2.0
```

## Flags

| Flag | Meaning |
|---|---|
| `--title <text>` | The new title. |
| `--body <text>` | The new text. |
| `--body-file <path>` | Read the new text from a file, or from standard input for -. |
| `--target <ref>` | The new branch or commit of the tag. |
| `--draft` | Make the release a draft. |
| `--publish` | Publish a draft. |
| `--prerelease` | Mark the release as a prerelease. |
| `--stable` | Remove the prerelease mark. |
| `--no-trace` | Send the text with no hidden trace line. |

## Exit codes

- 0 changed
- 1 a call failed, no release has the tag, or two have it
- 64 usage error, no change, or two flags that disagree
- 65 a guard rule or the prose lint refuses the text, and the command sends nothing
- 69 no usable driver, or the driver has no release verbs

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs release list to see the tags |
| lint | fix each finding that vcs printed, then run the command again |
| ok | check it with vcs release view <tag> |
| unavailable | stop and ask the user. This host has no release verbs yet |
| usage | give one tag and at least one change |
