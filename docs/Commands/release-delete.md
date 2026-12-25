# The `vcs release delete` command

Delete one release and its files. The tag stays unless you pass --with-tag. There is no undo.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release delete <tag> [--with-tag]
```

## Output

One row: deleted, tag.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release delete v1.2.0
deleted	v1.2.0
```

## Flags

| Flag | Meaning |
|---|---|
| `--with-tag` | Delete each release of the tag, and then the tag. It passes when there is nothing to delete. |

## Exit codes

- 0 deleted
- 1 a call failed, no release has the tag, or two have it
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
