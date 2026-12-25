# The `vcs auth logout` command

Delete the tokens that vcs stored for one host and for this repository. They leave the vault and the keyring. A token in another program stays there, and vcs still uses the tea login, or on GitHub the token of gh. A web session stays too, until vcs session logout ends it.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth logout [--host <host>]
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
$ vcs auth logout --host git.example.com
ok
```

## Exit codes

- 0 forgotten
- 1 there is no host, or a file cannot change
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | pass --host with the host to forget |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | run vcs auth logout --host <host> |
