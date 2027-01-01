# The `vcs release list` command

List the releases of the repository, newest first. A token that can write also sees the drafts.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release list [--limit <n>] [--json]
```

## Output

One row for each release, tab-separated: tag, state (draft, prerelease, or published), title, time, number of files, address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release list
v1.2.0	published	v1.2.0	2026-11-01T10:00:00Z	2	https://git.example/o/r/releases/tag/v1.2.0
```

## Flags

| Flag | Meaning |
|---|---|
| `--limit <n>` | The most releases to print. The default is 30. 0 prints every one. |

## Exit codes

- 0 listed
- 1 the call failed
- 64 usage error
- 69 no usable driver, or the driver has no release verbs

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the token and the host |
| ok | read one with vcs release view <tag> |
| unavailable | stop and ask the user. This host has no release verbs yet |
| usage | give no argument |
