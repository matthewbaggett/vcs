# The `vcs session logout` command

Delete the session of this host from the encrypted vault of vcs. When the vault holds nothing more, vcs deletes it and its key.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs session logout
```

## Output

`ok`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs session logout
ok
```

## Exit codes

- 0 deleted, or there was none
- 1 the delete failed
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | stop and tell the user what the error says about the vault |
| ok | none |
| unavailable | none |
| usage | run vcs session logout with no argument |
