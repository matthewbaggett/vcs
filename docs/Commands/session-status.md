# The `vcs session status` command

Tell whether the session that vcs keeps in its encrypted vault is still good, and when a sign-in stored it. It renews a dead one first, when the vault holds the remember cookie. When it is not good, it names the cause: vcs has no session, vcs cannot read it, or the server refuses it. An old session file moves into the vault only at session login, import, or logout of its host. vcs 0.0.16 and earlier read that file and not the vault.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs session status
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
$ vcs session status
ok
```

## Exit codes

- 0 the session is good
- 64 usage error
- 77 no session, or the server no longer accepts it

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | none |
| nosession | stop and ask the user to run vcs session login, or vcs session import |
| ok | none |
| unavailable | none |
| usage | run vcs session status with no argument |
