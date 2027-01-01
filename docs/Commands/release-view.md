# The `vcs release view` command

Print one release with its files and its text. A draft counts too.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release view <tag> [--json]
```

## Output

The row of the release, as release list prints it. Then one row for each file: asset, name, size in bytes, address. Then an empty line and the text.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release view v1.2.0
v1.2.0	published	v1.2.0	2026-11-01T10:00:00Z	1	https://git.example/o/r/releases/tag/v1.2.0
asset	tool.tgz	5120	https://git.example/o/r/releases/download/v1.2.0/tool.tgz

The retry release.
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 printed
- 1 the call failed, no release has the tag, or two have it
- 64 usage error
- 69 no usable driver, or the driver has no release verbs

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs release list to see the tags |
| ok | none |
| unavailable | stop and ask the user. This host has no release verbs yet |
| usage | give one tag |
